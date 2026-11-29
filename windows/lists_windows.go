//go:build windows

package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// A block list the shield can use. Each is downloaded once, cached in the data folder and refreshed
// when it is older than a week. Nothing is sent to these servers except the request for the file.
type blockList struct {
	file string
	url  string
	on   func(s Settings) bool
	max  int64
}

var blockLists = []blockList{
	{"hosts.txt", "https://raw.githubusercontent.com/StevenBlack/hosts/master/hosts", func(s Settings) bool { return s.ExtendedShield }, 32 << 20},
	{"easylist.txt", "https://easylist.to/easylist/easylist.txt", func(s Settings) bool { return s.ListEasyList }, 32 << 20},
	{"easyprivacy.txt", "https://easylist.to/easylist/easyprivacy.txt", func(s Settings) bool { return s.ListPrivacy }, 32 << 20},
}

// loadExtendedShield builds the rule engine from the cached lists at once, then refreshes any list
// that is missing or stale in the background and rebuilds.
func (a *app) loadExtendedShield() {
	if !a.settings.Shield {
		return
	}
	cfg := a.settings
	go func() {
		a.rebuildShield(cfg)
		stale := false
		client := &http.Client{Timeout: 60 * time.Second}
		for _, l := range blockLists {
			if !l.on(cfg) {
				continue
			}
			path := filepath.Join(a.dataDir, l.file)
			if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) < 7*24*time.Hour {
				continue
			}
			if downloadList(client, l, path) {
				stale = true
			}
		}
		if stale {
			a.rebuildShield(cfg)
		}
	}()
}

func downloadList(c *http.Client, l blockList, path string) bool {
	resp, err := c.Get(l.url)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			resp.Body.Close()
		}
		log.Println("shield: download failed:", l.file, err)
		return false
	}
	defer resp.Body.Close()
	tmp := path + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return false
	}
	_, cerr := copyLimited(out, resp.Body, l.max)
	out.Close()
	if cerr != nil {
		os.Remove(tmp)
		return false
	}
	return os.Rename(tmp, path) == nil
}

func (a *app) rebuildShield(cfg Settings) {
	eng := NewEngine()
	hosts := 0
	for _, l := range blockLists {
		if !l.on(cfg) {
			continue
		}
		f, err := os.Open(filepath.Join(a.dataDir, l.file))
		if err != nil {
			continue
		}
		if l.file == "hosts.txt" {
			hosts = a.shield.LoadHosts(f)
		} else {
			eng.Load(f)
		}
		f.Close()
	}
	a.shield.SetEngine(eng)
	log.Printf("shield: %d host entries, %d filter rules", hosts, eng.Size())
}
