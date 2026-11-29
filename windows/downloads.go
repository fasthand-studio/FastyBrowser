package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Download is one file in the Downloads folder, shown in the panel.
type Download struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Time int64  `json:"time"`
	Busy bool   `json:"busy"` // still being written
}

var busySuffixes = []string{".crdownload", ".partial", ".part", ".download"}

func isBusyName(name string) bool {
	l := strings.ToLower(name)
	for _, s := range busySuffixes {
		if strings.HasSuffix(l, s) {
			return true
		}
	}
	return false
}

// ListDownloads returns the newest files of a folder, newest first. WebView2 saves downloads to the
// Downloads folder and writes a ".crdownload" file while one is running, so the panel reads the
// folder rather than keeping a list of its own.
func ListDownloads(dir string, now time.Time, within time.Duration, limit int) []Download {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Download
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || strings.EqualFold(e.Name(), "desktop.ini") {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) > within {
			continue
		}
		name := e.Name()
		busy := isBusyName(name)
		if busy {
			for _, s := range busySuffixes {
				if strings.HasSuffix(strings.ToLower(name), s) {
					name = name[:len(name)-len(s)]
					break
				}
			}
		}
		out = append(out, Download{Name: name, Path: filepath.Join(dir, e.Name()), Size: info.Size(), Time: info.ModTime().Unix(), Busy: busy})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// CountBusy is how many downloads are running.
func CountBusy(dir string) int {
	entries, _ := os.ReadDir(dir)
	n := 0
	for _, e := range entries {
		if !e.IsDir() && isBusyName(e.Name()) {
			n++
		}
	}
	return n
}

// InsideDir reports whether path is a file directly inside dir (no tricks with "..").
func InsideDir(dir, path string) bool {
	d, err1 := filepath.Abs(dir)
	p, err2 := filepath.Abs(path)
	if err1 != nil || err2 != nil {
		return false
	}
	return strings.EqualFold(filepath.Dir(p), d)
}

var riskyExt = map[string]bool{
	".exe": true, ".msi": true, ".bat": true, ".cmd": true, ".com": true, ".scr": true, ".ps1": true, ".vbs": true, ".vbe": true,
	".js": true, ".jse": true, ".wsf": true, ".wsh": true, ".hta": true, ".lnk": true, ".reg": true, ".jar": true, ".msc": true, ".cpl": true,
	".appx": true, ".msix": true, ".application": true, ".gadget": true, ".pif": true, ".dll": true,
}

// IsRisky is true for files that run code when opened. The panel shows those in their folder
// instead of starting them, so one click never launches a program.
func IsRisky(name string) bool { return riskyExt[strings.ToLower(filepath.Ext(name))] }
