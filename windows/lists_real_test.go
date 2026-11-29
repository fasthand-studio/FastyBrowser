package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// With the real EasyList files (FASTY_TEST_LISTS), pages' own files must not be blocked and well-known
// ad requests must be.
func TestRealListsNoBreakage(t *testing.T) {
	dir := os.Getenv("FASTY_TEST_LISTS")
	if dir == "" {
		t.Skip("no lists")
	}
	e := NewEngine()
	st := time.Now()
	for _, f := range []string{"easylist.txt", "easyprivacy.txt"} {
		fh, err := os.Open(filepath.Join(dir, f))
		if err != nil {
			t.Skip(err)
		}
		e.Load(fh)
		fh.Close()
	}
	t.Logf("%d rules in %v", e.Size(), time.Since(st))
	type c struct {
		url, page string
		typ       reqType
		block     bool
	}
	cases := []c{
		{"https://www.google.com/search?q=cats", "www.google.com", tXHR, false},
		{"https://www.google.com/images/branding/googlelogo/2x/googlelogo_color_272x92dp.png", "www.google.com", tImage, false},
		{"https://github.githubassets.com/assets/app.js", "github.com", tScript, false},
		{"https://avatars.githubusercontent.com/u/1?v=4", "github.com", tImage, false},
		{"https://www.youtube.com/s/player/abc/player_ias.vflset/en_US/base.js", "www.youtube.com", tScript, false},
		{"https://i.ytimg.com/vi/abc/hqdefault.jpg", "www.youtube.com", tImage, false},
		{"https://en.wikipedia.org/w/load.php?modules=startup", "en.wikipedia.org", tScript, false},
		{"https://upload.wikimedia.org/wikipedia/commons/a/a9/Example.jpg", "en.wikipedia.org", tImage, false},
		{"https://cdn.jsdelivr.net/npm/react@18/umd/react.production.min.js", "example.org", tScript, false},
		{"https://fonts.gstatic.com/s/roboto/v30/a.woff2", "example.org", tFont, false},
		{"https://www.reddit.com/svc/shreddit/feeds/home", "www.reddit.com", tXHR, false},
		{"https://static.xx.fbcdn.net/rsrc.php/v3/y.js", "www.facebook.com", tScript, false},
		{"https://pagead2.googlesyndication.com/pagead/js/adsbygoogle.js", "news.example.com", tScript, true},
		{"https://securepubads.g.doubleclick.net/tag/js/gpt.js", "news.example.com", tScript, true},
		{"https://www.google-analytics.com/analytics.js", "news.example.com", tScript, true},
		{"https://www.googletagmanager.com/gtag/js?id=G-1", "news.example.com", tScript, true},
		{"https://connect.facebook.net/en_US/fbevents.js", "news.example.com", tScript, true},
	}
	for _, x := range cases {
		if got := e.Match(x.url, x.page, x.typ); got != x.block {
			t.Errorf("%s on %s: blocked=%v want %v", x.url, x.page, got, x.block)
		}
	}
	if n := len(e.CSS("example.org")); n < 1000 {
		t.Errorf("cosmetic css only %d bytes", n)
	} else {
		t.Logf("generic css %d bytes", n)
	}
}
