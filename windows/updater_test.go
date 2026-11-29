package main

import "testing"

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"windows-v1.4.0", "1.3.0", true},
		{"windows-v1.3.0", "1.3.0", false},
		{"v1.10.0", "1.9.9", true},
		{"1.3.1", "1.3.0", true},
		{"1.2.9", "1.3.0", false},
		{"windows-v1.4.0-beta", "1.3.0", true},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q,%q)=%v", c.a, c.b, got)
		}
	}
}

func TestLatestFor(t *testing.T) {
	rels := []ghRelease{
		{Tag: "v1.1.1"},
		{Tag: "windows-v1.3.0"},
		{Tag: "windows-v1.4.0", Prerelease: true},
		{Tag: "windows-v1.3.5", Draft: true},
		{Tag: "windows-v1.10.0", Assets: []ghAsset{{Name: "Fasty-Setup-1.10.0-x64.exe"}}},
	}
	r := latestFor(rels, "windows-v")
	if r == nil || r.Tag != "windows-v1.10.0" {
		t.Fatalf("got %+v", r)
	}
	if a := findAsset(r, "Fasty-Setup-", ".exe"); a == nil {
		t.Fatal("asset not found")
	}
}

func TestChecksumFor(t *testing.T) {
	h := "6eeb1c38" + "0000000000000000000000000000000000000000000000000000307e"
	sums := h + "  Fasty-Setup-1.3.0-x64.exe\n" + h[:8] + "bad  other\n"
	if got := checksumFor(sums, "Fasty-Setup-1.3.0-x64.exe"); got != h {
		t.Fatalf("got %q", got)
	}
	if checksumFor(sums, "nope") != "" {
		t.Fatal("unexpected match")
	}
}
