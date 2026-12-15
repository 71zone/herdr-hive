package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// version is set at release time: -ldflags "-X main.version=1.2.3".
var version = "dev"

const (
	releaseRepo      = "71zone/herdr-hive"
	maxDownload      = 200 << 20
	updateCheckEvery = 24 * time.Hour
)

func releasesURL() (string, error) {
	base := strings.TrimRight(os.Getenv("HIVE_DOWNLOAD_BASE"), "/")
	if base == "" {
		base = "https://github.com"
	}
	u, err := url.Parse(base)
	if err != nil || u.User != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid HIVE_DOWNLOAD_BASE: use a URL without credentials, query or fragment")
	}
	return base + "/" + releaseRepo + "/releases", nil
}

func releaseClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 || req.URL.User != nil {
			return errors.New("invalid release redirect")
		}
		first := via[0]
		if req.URL.Scheme == first.URL.Scheme && req.URL.Host == first.URL.Host {
			return nil
		}
		// GitHub serves release files through signed CDN redirects.
		if first.Method == http.MethodGet && first.URL.Host == "github.com" && req.URL.Scheme == "https" && req.URL.Host == "release-assets.githubusercontent.com" {
			return nil
		}
		return errors.New("unexpected release redirect host")
	}}
}

func downloadAsset(client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("User-Agent", "hive/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("GET %s: %s (the release may still be building; try again in a few minutes)", url, resp.Status)
		}
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxDownload {
		return nil, fmt.Errorf("GET %s: larger than %d MB", url, maxDownload>>20)
	}
	return b, nil
}

func latestRelease(client *http.Client) (string, error) {
	base, err := releasesURL()
	if err != nil {
		return "", err
	}
	resp, err := client.Head(base + "/latest")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HEAD %s: %s", resp.Request.URL, resp.Status)
	}
	_, tag, ok := strings.Cut(resp.Request.URL.Path, "/releases/tag/")
	if !ok || tag == "" || tag == "." || tag == ".." || strings.ContainsAny(tag, "/?#%") {
		return "", errors.New("latest release has no valid tag")
	}
	return tag, nil
}

func assetName(tag, goos, goarch string) string {
	return fmt.Sprintf("hive_%s_%s_%s.tar.gz", strings.TrimPrefix(tag, "v"), goos, goarch)
}

// compareVersions compares dotted numeric versions ("v1.2.3" or "1.2.3"). A
// pre-release suffix is ignored. It returns -1, 0 or 1.
func compareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := range 3 {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	var out [3]int
	for i, s := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(s)
	}
	return out
}

// selfUpdate downloads the release asset for goos/goarch, checks it against
// checksums.txt, and atomically replaces the file at exe.
func selfUpdate(client *http.Client, tag, exe, goos, goarch string) error {
	name := assetName(tag, goos, goarch)
	releases, err := releasesURL()
	if err != nil {
		return err
	}
	base := releases + "/download/" + tag + "/"
	sums, err := downloadAsset(client, base+"checksums.txt")
	if err != nil {
		return err
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = f[0]
		}
	}
	if want == "" {
		return fmt.Errorf("release %s has no build for %s/%s (checksums.txt has no entry for %s)", tag, goos, goarch, name)
	}
	archive, err := downloadAsset(client, base+name)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(archive); hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("checksum mismatch for %s: refusing to install", name)
	}
	bin, err := extractBinary(archive)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".hive-update-*")
	if err != nil {
		return fmt.Errorf("cannot write next to %s: %w", exe, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(bin); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), exe)
}

func extractBinary(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("archive has no hive binary")
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == "hive" {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

func cmdUpdate(args []string) error {
	c := newCommon("update")
	check := c.fs.Bool("check", false, "")
	force := c.fs.Bool("force", false, "")
	if _, err := c.parse(args); err != nil {
		return err
	}
	tag, err := latestRelease(releaseClient(30 * time.Second))
	if err != nil {
		return err
	}
	if version == "dev" && !*force {
		return fmt.Errorf("this is a dev build (built from source); latest release is %s. Use --force to replace it", tag)
	}
	if version != "dev" && compareVersions(version, tag) >= 0 {
		fmt.Printf("hive %s is up to date (latest %s)\n", version, tag)
		return nil
	}
	if *check {
		fmt.Printf("hive %s is available (you run %s): run `hive update`\n", tag, version)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	client := releaseClient(5 * time.Minute)
	if err := selfUpdate(client, tag, exe, runtime.GOOS, runtime.GOARCH); err != nil {
		return err
	}
	fmt.Printf("updated %s: %s -> %s\n", exe, version, tag)
	return nil
}

type updateCache struct {
	Checked time.Time `json:"checked"`
	Latest  string    `json:"latest"`
}

// updateNotice returns a one-line notice when a newer release exists, or "".
// It asks GitHub at most once per day (2 s timeout; a failure counts as a
// check, so being offline never slows later commands). It installs nothing.
func updateNotice(now time.Time) string {
	if version == "dev" || os.Getenv("HIVE_NO_UPDATE_CHECK") != "" {
		return ""
	}
	file := filepath.Join(stateRoot(), "update-check.json")
	var cache updateCache
	if b, err := os.ReadFile(file); err == nil {
		if json.Unmarshal(b, &cache) != nil {
			cache = updateCache{}
		}
	}
	if now.Sub(cache.Checked) >= updateCheckEvery {
		cache.Checked = now
		if tag, err := latestRelease(releaseClient(2 * time.Second)); err == nil {
			cache.Latest = tag
		}
		if b, err := json.Marshal(cache); err == nil {
			// The cache only rate-limits the check; a failed write means one more check.
			_ = os.MkdirAll(filepath.Dir(file), 0o755)
			_ = os.WriteFile(file, b, 0o644)
		}
	}
	if cache.Latest != "" && compareVersions(version, cache.Latest) < 0 {
		return fmt.Sprintf("hive %s is available (you run %s): run `hive update`", cache.Latest, version)
	}
	return ""
}
