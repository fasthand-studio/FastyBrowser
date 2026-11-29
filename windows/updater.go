package main

import (
	"strconv"
	"strings"
)

// Release shapes used by the update check. Only the fields Fasty needs are read.
type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Name       string    `json:"name"`
	Body       string    `json:"body"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Assets     []ghAsset `json:"assets"`
}

// parseVersion reads "windows-v1.4.0", "v1.4" or "1.4.0-beta" as numbers.
func parseVersion(s string) [3]int {
	var v [3]int
	s = strings.TrimLeft(strings.ToLower(s), "abcdefghijklmnopqrstuvwxyz-_ ")
	if i := strings.IndexAny(s, "-+ "); i >= 0 {
		s = s[:i]
	}
	for i, p := range strings.Split(s, ".") {
		if i > 2 {
			break
		}
		n, _ := strconv.Atoi(p)
		v[i] = n
	}
	return v
}

// newerVersion reports whether a is a later version than b.
func newerVersion(a, b string) bool {
	x, y := parseVersion(a), parseVersion(b)
	for i := 0; i < 3; i++ {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// latestFor finds the newest published release whose tag starts with prefix ("windows-v").
func latestFor(rels []ghRelease, prefix string) *ghRelease {
	var best *ghRelease
	for i := range rels {
		r := &rels[i]
		if r.Draft || r.Prerelease || !strings.HasPrefix(r.Tag, prefix) {
			continue
		}
		if best == nil || newerVersion(r.Tag, best.Tag) {
			best = r
		}
	}
	return best
}

// findAsset returns the first asset whose name has the prefix and suffix.
func findAsset(r *ghRelease, prefix, suffix string) *ghAsset {
	for i := range r.Assets {
		n := r.Assets[i].Name
		if strings.HasPrefix(n, prefix) && strings.HasSuffix(n, suffix) {
			return &r.Assets[i]
		}
	}
	return nil
}

// checksumFor reads "sha256  filename" lines (sha256sum format) and returns the hash for name.
func checksumFor(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) >= 2 && strings.TrimPrefix(f[len(f)-1], "*") == name && len(f[0]) == 64 {
			return strings.ToLower(f[0])
		}
	}
	return ""
}
