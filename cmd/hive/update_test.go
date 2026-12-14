package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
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
	auth      []string
	accepts   map[string]string
}

// newFakeReleases serves a release whose linux/amd64 and darwin/arm64 assets
// hold archive; checksum is what checksums.txt claims for them.
func newFakeReleases(t *testing.T, tag string, archive []byte, checksum string) *fakeReleases {
	t.Helper()
	f := &fakeReleases{accepts: map[string]string{}}
	mux := http.NewServeMux()
	var base string
	mux.HandleFunc("/repos/"+releaseRepo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		f.latestHit.Add(1)
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		var assets []map[string]string
		for _, plat := range []string{"linux_amd64", "darwin_arm64"} {
			n := fmt.Sprintf("hive_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), plat)
			assets = append(assets, map[string]string{"name": n, "url": base + "/assets/" + n})
		}
		assets = append(assets, map[string]string{"name": "checksums.txt", "url": base + "/assets/checksums.txt"})
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": assets})
	})
	mux.HandleFunc("/assets/", func(w http.ResponseWriter, r *http.Request) {
		n := strings.TrimPrefix(r.URL.Path, "/assets/")
		f.accepts[n] = r.Header.Get("Accept")
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		if n == "checksums.txt" {
			for _, plat := range []string{"linux_amd64", "darwin_arm64"} {
				fmt.Fprintf(w, "%s  hive_%s_%s.tar.gz\n", checksum, strings.TrimPrefix(tag, "v"), plat)
			}
			return
		}
		_, _ = w.Write(archive)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	base = f.srv.URL
	t.Setenv("HIVE_UPDATE_API", f.srv.URL)
	return f
}

func sumHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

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

func TestSelfUpdateReplacesBinaryAndSendsToken(t *testing.T) {
	arc := tarball(t, "hive", []byte("NEW BINARY"))
	f := newFakeReleases(t, "v0.2.0", arc, sumHex(arc))
	exe := filepath.Join(t.TempDir(), "hive")
	mustWriteFile(t, exe, []byte("OLD"), 0o755)
	rel, err := latestRelease(http.DefaultClient, "tok123")
	if err != nil {
		t.Fatal(err)
	}
	if err := selfUpdate(http.DefaultClient, rel, "tok123", exe, "linux", "amd64"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	st, _ := os.Stat(exe)
	if string(got) != "NEW BINARY" || st.Mode().Perm()&0o111 == 0 {
		t.Fatalf("content %q mode %v", got, st.Mode())
	}
	for _, a := range f.auth {
		if a != "Bearer tok123" {
			t.Fatalf("auth header %q", a)
		}
	}
	if f.accepts["hive_0.2.0_linux_amd64.tar.gz"] != "application/octet-stream" {
		t.Fatalf("asset must be fetched as octet-stream (works with and without a token): %v", f.accepts)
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
	rel, _ := latestRelease(http.DefaultClient, "")
	if err := selfUpdate(http.DefaultClient, rel, "", exe, "linux", "amd64"); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err %v", err)
	}
	if err := selfUpdate(http.DefaultClient, rel, "", exe, "windows", "amd64"); err == nil || !strings.Contains(err.Error(), "no build for windows/amd64") {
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
	t.Setenv("HIVE_UPDATE_API", "http://127.0.0.1:1")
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
