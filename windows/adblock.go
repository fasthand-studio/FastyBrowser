package main

import (
	"bufio"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"
)

/*
  A filter engine for the list format used by EasyList and EasyPrivacy ("Adblock Plus" syntax).

  Network rules   ||ads.example.com^   |https://x/ban*ner   /ads/   with options such as
                  $script,image,third-party,domain=a.com|~b.com, and @@ exceptions.
  Page rules      ##.ad-banner   site.com##div[id^="ad_"]   site.com#@#.sponsor (exception)

  Rules that need a scripting engine (+js, :has-text, redirects, regular expressions) are left out
  on purpose: skipping a rule is safe, guessing wrong breaks sites.
*/

type reqType uint16

const (
	tScript reqType = 1 << iota
	tImage
	tStyle
	tXHR
	tMedia
	tFont
	tPing
	tOther
	tSubdoc
	tDoc
)

type rule struct {
	pat       string
	hostAnch  bool
	startAnch bool
	endAnch   bool
	plain     bool // no * or ^
	types     reqType
	notTypes  reqType
	third     int8 // 1 only third-party, -1 only first-party
	inc, exc  []string
	important bool
}

// Engine holds parsed rules. It is read by many goroutines and replaced as a whole on updates.
type Engine struct {
	mu      sync.RWMutex
	block   map[string][]*rule
	blockG  []*rule
	allow   map[string][]*rule
	allowG  []*rule
	hide    map[string][]string
	hideEx  map[string][]string
	generic []string
	gcss    string
	n       int
}

func NewEngine() *Engine {
	return &Engine{
		block: map[string][]*rule{}, allow: map[string][]*rule{},
		hide: map[string][]string{}, hideEx: map[string][]string{},
	}
}

// Size is the number of rules that were understood.
func (e *Engine) Size() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.n
}

var unsupportedOpt = map[string]bool{
	"csp": true, "redirect": true, "redirect-rule": true, "removeparam": true, "queryprune": true, "rewrite": true,
	"badfilter": true, "replace": true, "popup": true, "document": true, "doc": true, "elemhide": true,
	"ehide": true, "generichide": true, "ghide": true, "genericblock": true, "websocket": true, "webrtc": true,
	"cname": true, "header": true, "permissions": true, "shide": true, "specifichide": true, "inline-script": true,
	"inline-font": true, "empty": true, "mp4": true, "match-case": true, "strict1p": true, "strict3p": true,
	"to": true, "from": true, "method": true, "denyallow": true, "ipaddress": true, "urlskip": true,
}

func isAlnum(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c >= 'A' && c <= 'Z'
}

func isSep(c byte) bool { return !isAlnum(c) && c != '_' && c != '-' && c != '.' && c != '%' }

// Load reads a list and adds every rule it understands. It returns how many were added.
func (e *Engine) Load(r io.Reader) int {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	added := 0
	e.mu.Lock()
	defer e.mu.Unlock()
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '!' || line[0] == '[' {
			continue
		}
		if e.addCosmetic(line) {
			added++
			continue
		}
		if strings.Contains(line, "##") || strings.Contains(line, "#@#") || strings.Contains(line, "#?#") ||
			strings.Contains(line, "#$#") || strings.Contains(line, "#%#") || strings.Contains(line, "#@$#") {
			continue
		}
		exception := false
		if strings.HasPrefix(line, "@@") {
			exception = true
			line = line[2:]
		}
		rl, ok := parseRule(line)
		if !ok {
			continue
		}
		key := indexToken(rl)
		switch {
		case exception && key == "":
			e.allowG = append(e.allowG, rl)
		case exception:
			e.allow[key] = append(e.allow[key], rl)
		case key == "":
			e.blockG = append(e.blockG, rl)
		default:
			e.block[key] = append(e.block[key], rl)
		}
		added++
	}
	e.n += added
	e.gcss = ""
	return added
}

func parseRule(line string) (*rule, bool) {
	rl := &rule{}
	pat := line
	if i := strings.LastIndexByte(line, '$'); i >= 0 && !strings.ContainsAny(line[i+1:], "/*") {
		pat = line[:i]
		for _, o := range strings.Split(line[i+1:], ",") {
			o = strings.TrimSpace(o)
			neg := strings.HasPrefix(o, "~")
			o = strings.TrimPrefix(o, "~")
			name, val, _ := strings.Cut(o, "=")
			name = strings.ToLower(name)
			if unsupportedOpt[name] {
				return nil, false
			}
			var t reqType
			switch name {
			case "script":
				t = tScript
			case "image":
				t = tImage
			case "stylesheet", "css":
				t = tStyle
			case "xmlhttprequest", "xhr":
				t = tXHR
			case "media":
				t = tMedia
			case "font":
				t = tFont
			case "ping":
				t = tPing
			case "other", "object", "object-subrequest":
				t = tOther
			case "subdocument", "frame":
				t = tSubdoc
			case "third-party", "3p":
				rl.third = 1
				if neg {
					rl.third = -1
				}
				continue
			case "first-party", "1p":
				rl.third = -1
				if neg {
					rl.third = 1
				}
				continue
			case "important":
				rl.important = true
				continue
			case "all", "":
				continue
			case "domain":
				for _, d := range strings.Split(val, "|") {
					d = strings.ToLower(strings.TrimSpace(d))
					if d == "" {
						continue
					}
					if strings.HasPrefix(d, "~") {
						rl.exc = append(rl.exc, d[1:])
					} else {
						rl.inc = append(rl.inc, d)
					}
				}
				continue
			default:
				return nil, false // an option this engine does not know
			}
			if neg {
				rl.notTypes |= t
			} else {
				rl.types |= t
			}
		}
	}
	if len(pat) >= 2 && pat[0] == '/' && pat[len(pat)-1] == '/' {
		return nil, false // regular expression
	}
	pat = strings.ToLower(pat)
	switch {
	case strings.HasPrefix(pat, "||"):
		rl.hostAnch = true
		pat = pat[2:]
	case strings.HasPrefix(pat, "|"):
		rl.startAnch = true
		pat = pat[1:]
	}
	if strings.HasSuffix(pat, "|") {
		rl.endAnch = true
		pat = pat[:len(pat)-1]
	}
	if !rl.hostAnch && !rl.startAnch {
		pat = strings.TrimLeft(pat, "*")
	}
	if !rl.endAnch {
		pat = strings.TrimRight(pat, "*")
	}
	if pat == "" && len(rl.inc) == 0 {
		return nil, false
	}
	if len(pat) < 3 && len(rl.inc) == 0 && !rl.hostAnch {
		return nil, false // too short to be safe
	}
	rl.pat = pat
	rl.plain = !strings.ContainsAny(pat, "*^")
	return rl, true
}

// indexToken picks the part of the rule a matching address must contain.
func indexToken(r *rule) string {
	p := r.pat
	best := ""
	i := 0
	for i < len(p) {
		if !isAlnum(p[i]) {
			i++
			continue
		}
		j := i
		for j < len(p) && isAlnum(p[j]) {
			j++
		}
		leftOK := i > 0 || r.hostAnch || r.startAnch
		rightOK := j < len(p) || r.endAnch
		if i > 0 && p[i-1] == '*' {
			leftOK = false
		}
		if j < len(p) && p[j] == '*' {
			rightOK = false
		}
		if leftOK && rightOK && j-i >= 3 && j-i > len(best) {
			best = p[i:j]
		}
		i = j
	}
	return best
}

func matchHere(p, s string, end bool) bool {
	for len(p) > 0 {
		switch p[0] {
		case '*':
			for len(p) > 0 && p[0] == '*' {
				p = p[1:]
			}
			if len(p) == 0 {
				return true
			}
			for i := 0; i <= len(s); i++ {
				if matchHere(p, s[i:], end) {
					return true
				}
			}
			return false
		case '^':
			if len(s) == 0 {
				p = p[1:]
				continue
			}
			if !isSep(s[0]) {
				return false
			}
			p, s = p[1:], s[1:]
		default:
			if len(s) == 0 || s[0] != p[0] {
				return false
			}
			p, s = p[1:], s[1:]
		}
	}
	return !end || len(s) == 0
}

var twoLevel = map[string]bool{
	"co.uk": true, "org.uk": true, "ac.uk": true, "gov.uk": true, "com.au": true, "net.au": true, "org.au": true,
	"co.jp": true, "com.br": true, "co.in": true, "com.cn": true, "co.nz": true, "co.za": true, "com.mx": true,
	"com.tr": true, "com.sg": true, "com.hk": true, "com.tw": true, "co.kr": true, "com.ar": true, "com.bd": true,
}

// siteOf returns the registrable part of a host: "a.b.example.co.uk" gives "example.co.uk".
func siteOf(host string) string {
	parts := strings.Split(host, ".")
	n := len(parts)
	if n <= 2 {
		return host
	}
	if twoLevel[parts[n-2]+"."+parts[n-1]] && n >= 3 {
		return strings.Join(parts[n-3:], ".")
	}
	return strings.Join(parts[n-2:], ".")
}

func urlHost(u string) (host string, start int) {
	i := strings.Index(u, "://")
	if i < 0 {
		return "", 0
	}
	start = i + 3
	end := len(u)
	for k := start; k < len(u); k++ {
		if c := u[k]; c == '/' || c == '?' || c == '#' || c == ':' {
			end = k
			break
		}
	}
	if at := strings.LastIndexByte(u[start:end], '@'); at >= 0 {
		start += at + 1
	}
	return u[start:end], start
}

func domainIn(host string, list []string) bool {
	for _, d := range list {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func (r *rule) matches(u string, hostStart int, host, page string, third bool, typ reqType) bool {
	if r.types != 0 && r.types&typ == 0 {
		return false
	}
	if r.notTypes&typ != 0 {
		return false
	}
	if r.third == 1 && !third || r.third == -1 && third {
		return false
	}
	if len(r.inc) > 0 && !domainIn(page, r.inc) {
		return false
	}
	if len(r.exc) > 0 && domainIn(page, r.exc) {
		return false
	}
	if r.pat == "" {
		return true
	}
	at := func(pos int) bool {
		if r.plain {
			rest := u[pos:]
			if r.endAnch {
				return rest == r.pat
			}
			return strings.HasPrefix(rest, r.pat)
		}
		return matchHere(r.pat, u[pos:], r.endAnch)
	}
	switch {
	case r.hostAnch:
		if hostStart <= 0 {
			return false
		}
		hostEnd := hostStart + len(host)
		if at(hostStart) {
			return true
		}
		for k := hostStart; k < hostEnd; k++ {
			if u[k] == '.' && at(k+1) {
				return true
			}
		}
		return false
	case r.startAnch:
		return at(0)
	case r.plain && !r.endAnch:
		return strings.Contains(u, r.pat)
	case r.plain:
		return strings.HasSuffix(u, r.pat)
	}
	for k := 0; k < len(u); k++ {
		if at(k) {
			return true
		}
	}
	return false
}

func urlTokens(u string) []string {
	var out []string
	i := 0
	for i < len(u) {
		if !isAlnum(u[i]) {
			i++
			continue
		}
		j := i
		for j < len(u) && isAlnum(u[j]) {
			j++
		}
		if j-i >= 3 {
			out = append(out, u[i:j])
		}
		i = j
	}
	return out
}

func (e *Engine) any(idx map[string][]*rule, gen []*rule, toks []string, u string, hs int, host, page string, third bool, typ reqType, importantOnly bool) bool {
	test := func(rs []*rule) bool {
		for _, r := range rs {
			if importantOnly && !r.important {
				continue
			}
			if r.matches(u, hs, host, page, third, typ) {
				return true
			}
		}
		return false
	}
	for _, t := range toks {
		if test(idx[t]) {
			return true
		}
	}
	return test(gen)
}

// Match reports whether a request should be blocked. pageHost is the site the request belongs to.
func (e *Engine) Match(reqURL, pageHost string, typ reqType) bool {
	if e == nil {
		return false
	}
	u := strings.ToLower(reqURL)
	host, hs := urlHost(u)
	if host == "" {
		return false
	}
	page := strings.ToLower(pageHost)
	third := page != "" && siteOf(host) != siteOf(page)
	toks := urlTokens(u)
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.n == 0 {
		return false
	}
	if e.any(e.block, e.blockG, toks, u, hs, host, page, third, typ, true) {
		return true
	}
	if e.any(e.allow, e.allowG, toks, u, hs, host, page, third, typ, false) {
		return false
	}
	return e.any(e.block, e.blockG, toks, u, hs, host, page, third, typ, false)
}

var (
	reSimple = regexp.MustCompile(`^[A-Za-z0-9_#.\-\[\]="'~|^$*:>+() ,]+$`)
	badSel   = []string{":-abp-", ":has-text(", ":xpath", ":matches", ":upward", ":remove", ":style(", ":min-text", ":watch", ":contains(", ":nth-ancestor", ":others", "+js("}
)

// addCosmetic handles "##" and "#@#" rules. It reports whether the line was one of them.
func (e *Engine) addCosmetic(line string) bool {
	i := strings.Index(line, "#@#")
	exception := true
	if i < 0 {
		i = strings.Index(line, "##")
		exception = false
		if i < 0 {
			return false
		}
	}
	sel := strings.TrimSpace(line[i+2+map[bool]int{true: 1, false: 0}[exception]:])
	if sel == "" || !reSimple.MatchString(sel) || strings.ContainsAny(sel, "{}") {
		return true // recognised as cosmetic but not usable
	}
	for _, b := range badSel {
		if strings.Contains(sel, b) {
			return true
		}
	}
	var domains []string
	hasNeg := false
	if line[:i] != "" {
		for _, d := range strings.Split(strings.ToLower(line[:i]), ",") {
			d = strings.TrimSpace(d)
			if strings.HasPrefix(d, "~") {
				hasNeg = true
				continue
			}
			if d != "" {
				domains = append(domains, d)
			}
		}
		if len(domains) == 0 && hasNeg {
			return true // generic with exclusions: skipped
		}
	}
	if exception {
		if len(domains) == 0 {
			domains = []string{""}
		}
		for _, d := range domains {
			e.hideEx[d] = append(e.hideEx[d], sel)
		}
		return true
	}
	if len(domains) == 0 {
		e.generic = append(e.generic, sel)
		return true
	}
	for _, d := range domains {
		e.hide[d] = append(e.hide[d], sel)
	}
	return true
}

func joinCSS(sels []string) string {
	var b strings.Builder
	for i := 0; i < len(sels); i += 40 {
		j := i + 40
		if j > len(sels) {
			j = len(sels)
		}
		b.WriteString(strings.Join(sels[i:j], ","))
		b.WriteString("{display:none!important}\n")
	}
	return b.String()
}

// CSS returns the style rules that hide ad containers on a site.
func (e *Engine) CSS(host string) string {
	if e == nil {
		return ""
	}
	host = strings.ToLower(host)
	e.mu.Lock()
	if e.gcss == "" && len(e.generic) > 0 {
		e.gcss = joinCSS(e.generic)
	}
	e.mu.Unlock()
	e.mu.RLock()
	defer e.mu.RUnlock()
	skip := map[string]bool{}
	for d, sels := range e.hideEx {
		if d == "" || host == d || strings.HasSuffix(host, "."+d) {
			for _, s := range sels {
				skip[s] = true
			}
		}
	}
	var specific []string
	for h := host; h != ""; {
		for _, s := range e.hide[h] {
			if !skip[s] {
				specific = append(specific, s)
			}
		}
		i := strings.IndexByte(h, '.')
		if i < 0 {
			break
		}
		h = h[i+1:]
	}
	sort.Strings(specific)
	css := e.gcss
	if len(skip) > 0 && len(e.generic) > 0 {
		var kept []string
		for _, s := range e.generic {
			if !skip[s] {
				kept = append(kept, s)
			}
		}
		css = joinCSS(kept)
	}
	return css + joinCSS(specific)
}
