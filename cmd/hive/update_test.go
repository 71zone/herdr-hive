package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func tarball(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type fakeReleases struct {
	srv       *httptest.Server
	latestHit atomic.Int32
	octet     atomic.Bool
}

func newFakeReleases(t *testing.T, tag string, archive []byte, checksum string) *fakeReleases {
	t.Helper()
	f := &fakeReleases{}
	mux := http.NewServeMux()
	root := "/" + releaseRepo + "/releases/"
	mux.HandleFunc("HEAD "+root+"latest", func(w http.ResponseWriter, r *http.Request) {
		f.latestHit.Add(1)
		http.Redirect(w, r, root+"tag/"+tag, http.StatusFound)
	})
	mux.HandleFunc("HEAD "+root+"tag/"+tag, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	download := root + "download/" + tag + "/"
	mux.HandleFunc("GET "+download+"checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		for _, plat := range []string{"linux_amd64", "linux_arm64", "darwin_amd64", "darwin_arm64"} {
			fmt.Fprintf(w, "%s  hive_%s_%s.tar.gz\n", checksum, strings.TrimPrefix(tag, "v"), plat)
		}
	})
	mux.HandleFunc("GET "+download+"{name}", func(w http.ResponseWriter, r *http.Request) {
		if archive == nil {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Accept") == "application/octet-stream" && r.PathValue("name") == "hive_0.2.0_linux_amd64.tar.gz" {
			f.octet.Store(true)
		}
		_, _ = w.Write(archive)
	})
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.Header["Authorization"]; ok {
			t.Error("unexpected Authorization header")
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.srv.Close)
	t.Setenv("HIVE_DOWNLOAD_BASE", f.srv.URL+"/")
	t.Setenv("GITHUB_TOKEN", "ignored")
	t.Setenv("GH_TOKEN", "ignored")
	return f
}

func sumHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestInstallRelease(t *testing.T) {
	script := []byte("#!/bin/sh\necho skill-args: \"$@\"\n")
	arc := tarball(t, "hive", script)
	for _, tc := range []struct {
		name, pin, checksum, want string
		archive                   []byte
	}{
		{"latest", "", sumHex(arc), "skill-args: skill install --to omp", arc},
		{"pinned", "v0.2.0", sumHex(arc), "skill-args: skill install --to omp", arc},
		{"checksum", "", "wrong", "checksum mismatch", arc},
		{"missing", "", sumHex(arc), "release may still be building", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeReleases(t, "v0.2.0", tc.archive, tc.checksum)
			home := t.TempDir()
			dir := filepath.Join(home, ".local", "bin")
			cmd := exec.Command("sh", "../../install.sh", "--skill", "omp")
			cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "HIVE_VERSION=" + tc.pin,
				"HIVE_DOWNLOAD_BASE=" + f.srv.URL, "GITHUB_TOKEN=ignored", "GH_TOKEN=ignored"}
			if tc.pin != "" {
				dir = filepath.Join(home, "custom bin")
				cmd.Env = append(cmd.Env, "HIVE_INSTALL_DIR="+dir)
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			exe := filepath.Join(dir, "hive")
			mustWriteFile(t, exe, []byte("OLD"), 0o755)
			out, err := cmd.CombinedOutput()
			success := tc.checksum == sumHex(arc) && tc.archive != nil
			if (err == nil) != success || !strings.Contains(string(out), tc.want) {
				t.Fatalf("install: %v: %s", err, out)
			}
			if (tc.pin == "") != (f.latestHit.Load() == 1) {
				t.Fatalf("unexpected latest requests: %d", f.latestHit.Load())
			}
			want := []byte("OLD")
			if success {
				want = script
				if !strings.Contains(string(out), dir+" is not in your PATH") {
					t.Fatalf("missing PATH hint: %s", out)
				}
			}
			if got, err := os.ReadFile(exe); err != nil || !bytes.Equal(got, want) {
				t.Fatalf("installed binary %q: %v", got, err)
			}
		})
	}
}

func TestSelfUpdateMissingAsset(t *testing.T) {
	newFakeReleases(t, "v0.2.0", nil, "unused")
	err := selfUpdate(releaseClient(time.Second), "v0.2.0", filepath.Join(t.TempDir(), "hive"), "linux", "amd64")
	if err == nil || !strings.Contains(err.Error(), "release may still be building") {
		t.Fatalf("missing build: %v", err)
	}
}

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"v0.1.0", "0.1.0", 0}, {"0.1.9", "0.1.10", -1}, {"1.0.0", "0.9.9", 1},
		{"v0.2.0", "v0.10.0", -1}, {"1.2.3-rc1", "1.2.3", 0}, {"dev", "0.0.1", -1},
	} {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%q,%q)=%d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSelfUpdateReplacesBinaryWithoutToken(t *testing.T) {
	arc := tarball(t, "hive", []byte("NEW BINARY"))
	f := newFakeReleases(t, "v0.2.0", arc, sumHex(arc))
	exe := filepath.Join(t.TempDir(), "hive")
	mustWriteFile(t, exe, []byte("OLD"), 0o755)
	client := releaseClient(time.Second)
	rel, err := latestRelease(client)
	if err != nil {
		t.Fatal(err)
	}
	if err := selfUpdate(client, rel, exe, "linux", "amd64"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	st, _ := os.Stat(exe)
	if string(got) != "NEW BINARY" || st.Mode().Perm()&0o111 == 0 {
		t.Fatalf("content %q mode %v", got, st.Mode())
	}
	if !f.octet.Load() {
		t.Fatal("expected the linux/amd64 archive as octet-stream")
	}
	if entries, _ := os.ReadDir(filepath.Dir(exe)); len(entries) != 1 {
		t.Fatalf("temp file left behind: %v", entries)
	}
}

func TestSelfUpdateRejectsBadChecksumAndMissingPlatform(t *testing.T) {
	arc := tarball(t, "hive", []byte("EVIL"))
	newFakeReleases(t, "v0.2.0", arc, strings.Repeat("0", 64))
	exe := filepath.Join(t.TempDir(), "hive")
	mustWriteFile(t, exe, []byte("OLD"), 0o755)
	rel, err := latestRelease(http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	if err := selfUpdate(http.DefaultClient, rel, exe, "linux", "amd64"); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err %v", err)
	}
	if err := selfUpdate(http.DefaultClient, rel, exe, "windows", "amd64"); err == nil || !strings.Contains(err.Error(), "no build for windows/amd64") {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "OLD" {
		t.Fatalf("binary changed: %q", got)
	}
}

func TestUpdateRefusesDevBuildWithoutForce(t *testing.T) {
	arc := tarball(t, "hive", []byte("x"))
	newFakeReleases(t, "v0.2.0", arc, sumHex(arc))
	t.Setenv("GITHUB_TOKEN", "t")
	if err := cmdUpdate(nil); err == nil || !strings.Contains(err.Error(), "dev build") {
		t.Fatalf("err %v", err)
	}
}

func TestUpdateNoticeAsksOncePerDay(t *testing.T) {
	arc := tarball(t, "hive", []byte("x"))
	f := newFakeReleases(t, "v0.3.0", arc, sumHex(arc))
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("GITHUB_TOKEN", "t")
	old := version
	version = "0.2.0"
	defer func() { version = old }()

	now := time.Now()
	n := updateNotice(now)
	if !strings.Contains(n, "v0.3.0 is available") || !strings.Contains(n, "hive update") {
		t.Fatalf("notice %q", n)
	}
	if n2 := updateNotice(now.Add(time.Hour)); n2 != n || f.latestHit.Load() != 1 {
		t.Fatalf("second call within a day must use the cache: hits=%d notice=%q", f.latestHit.Load(), n2)
	}
	updateNotice(now.Add(25 * time.Hour))
	if f.latestHit.Load() != 2 {
		t.Fatalf("cache must expire after a day: hits=%d", f.latestHit.Load())
	}
	version = "0.3.0"
	if n := updateNotice(now.Add(26 * time.Hour)); n != "" {
		t.Fatalf("up to date but got %q", n)
	}
	version = "0.2.0"
	t.Setenv("HIVE_NO_UPDATE_CHECK", "1")
	if n := updateNotice(now.Add(27 * time.Hour)); n != "" {
		t.Fatalf("opt-out ignored: %q", n)
	}
}

func TestUpdateNoticeSurvivesOffline(t *testing.T) {
	t.Setenv("HIVE_DOWNLOAD_BASE", "http://127.0.0.1:1")
	t.Setenv("HIVE_STATE_DIR", t.TempDir())
	t.Setenv("GITHUB_TOKEN", "t")
	old := version
	version = "0.2.0"
	defer func() { version = old }()
	if n := updateNotice(time.Now()); n != "" {
		t.Fatalf("notice %q", n)
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("HIVE_STATE_DIR"), "update-check.json"))
	if len(b) == 0 {
		t.Fatal("a failed check must still be recorded so offline use stays fast")
	}
}
