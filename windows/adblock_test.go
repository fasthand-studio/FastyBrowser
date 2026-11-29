package main

import (
	"strings"
	"testing"
)

const sampleList = `[Adblock Plus 2.0]
! comment
||ads.example.com^
||tracker.net^$third-party
/banner/ads/*
|https://bad.example/x.js|
&adsize=
@@||ads.example.com/allowed/$script
||cdn.site.com/ads.js$script,domain=news.com|~sub.news.com
||img.example.org^$image
/regex.+/
||x.com^$csp=default-src
##.ad-banner
news.com##div[id^="ad_"]
news.com#@#.ad-banner
shop.com##.promo
`

func load(t *testing.T) *Engine {
	e := NewEngine()
	if n := e.Load(strings.NewReader(sampleList)); n < 10 {
		t.Fatalf("only %d rules understood", n)
	}
	return e
}

func TestEngineNetwork(t *testing.T) {
	e := load(t)
	cases := []struct {
		url, page string
		typ       reqType
		want      bool
	}{
		{"https://ads.example.com/x.gif", "site.org", tImage, true},
		{"https://sub.ads.example.com/x.gif", "site.org", tImage, true},
		{"https://notads.example.com/x.gif", "site.org", tImage, false},
		{"https://ads.example.com/allowed/a.js", "site.org", tScript, false},
		{"https://ads.example.com/allowed/a.js", "site.org", tImage, true},
		{"https://tracker.net/p", "site.org", tXHR, true},
		{"https://tracker.net/p", "tracker.net", tXHR, false},
		{"https://www.tracker.net/p", "a.tracker.net", tXHR, false},
		{"https://site.org/banner/ads/1.png", "site.org", tImage, true},
		{"https://site.org/banner/ad/1.png", "site.org", tImage, false},
		{"https://bad.example/x.js", "site.org", tScript, true},
		{"https://bad.example/x.js?v=1", "site.org", tScript, false},
		{"https://site.org/p?q=1&adsize=300", "site.org", tOther, true},
		{"https://cdn.site.com/ads.js", "news.com", tScript, true},
		{"https://cdn.site.com/ads.js", "sub.news.com", tScript, false},
		{"https://cdn.site.com/ads.js", "other.com", tScript, false},
		{"https://img.example.org/a.png", "site.org", tImage, true},
		{"https://img.example.org/a.js", "site.org", tScript, false}, // image-only rule
		{"https://x.com/a", "site.org", tScript, false},              // $csp rules are skipped
		{"https://example.net/page", "site.org", tScript, false},
	}
	for _, c := range cases {
		got := e.Match(c.url, c.page, c.typ)
		if got != c.want {
			t.Errorf("Match(%q, page %q, %d) = %v, want %v", c.url, c.page, c.typ, got, c.want)
		}
	}
}

func TestEngineCosmetic(t *testing.T) {
	e := load(t)
	g := e.CSS("example.org")
	if !strings.Contains(g, ".ad-banner") || strings.Contains(g, "ad_") || strings.Contains(g, ".promo") {
		t.Fatalf("generic css wrong: %q", g)
	}
	n := e.CSS("www.news.com")
	if !strings.Contains(n, `div[id^="ad_"]`) || strings.Contains(n, ".ad-banner") {
		t.Fatalf("news.com css wrong (exception should drop .ad-banner): %q", n)
	}
	if !strings.Contains(e.CSS("shop.com"), ".promo") {
		t.Fatal("shop.com rule missing")
	}
}

func TestMatchHere(t *testing.T) {
	for _, c := range []struct {
		p, s string
		end  bool
		want bool
	}{
		{"ads^", "ads/x", false, true},
		{"ads^", "ads", false, true},
		{"ads^", "adsx", false, false},
		{"a*b", "axxxb", true, true},
		{"a*b", "axxxbc", true, false},
		{"a*b", "axxxbc", false, true},
	} {
		if got := matchHere(c.p, c.s, c.end); got != c.want {
			t.Errorf("matchHere(%q,%q,%v)=%v", c.p, c.s, c.end, got)
		}
	}
}

func TestSiteOf(t *testing.T) {
	for in, want := range map[string]string{
		"a.b.example.com": "example.com", "example.com": "example.com", "x.example.co.uk": "example.co.uk", "localhost": "localhost",
	} {
		if got := siteOf(in); got != want {
			t.Errorf("siteOf(%q)=%q want %q", in, got, want)
		}
	}
}

func BenchmarkMatch(b *testing.B) {
	e := NewEngine()
	var sb strings.Builder
	for i := 0; i < 60000; i++ {
		sb.WriteString("||host")
		sb.WriteString(strings.Repeat("x", i%7+3))
		sb.WriteString(string(rune('a' + i%26)))
		sb.WriteString(".com^\n")
	}
	e.Load(strings.NewReader(sb.String()))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e.Match("https://www.example.com/assets/app.js?v=3", "example.com", tScript)
	}
}
