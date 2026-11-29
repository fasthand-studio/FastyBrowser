//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const releasesAPI = "https://api.github.com/repos/fasthand-studio/FastyBrowser/releases?per_page=30"

// updateInfo is what the last check found.
type updateInfo struct {
	Version   string
	Installer *ghAsset
	Sums      *ghAsset
	Notes     string
}

func httpGetJSON(url string, v any) error {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Fasty-update-check")
	c := &http.Client{Timeout: 20 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(v)
}

// checkUpdate asks GitHub for the newest Windows release.
func checkUpdate() (*updateInfo, error) {
	var rels []ghRelease
	if err := httpGetJSON(releasesAPI, &rels); err != nil {
		return nil, errors.New("Could not reach GitHub to check for updates.")
	}
	r := latestFor(rels, "windows-v")
	if r == nil || !newerVersion(r.Tag, appVersion) {
		return nil, nil
	}
	in := findAsset(r, "Fasty-Setup-", ".exe")
	sums := findAsset(r, "SHA256SUMS", ".txt")
	if in == nil || sums == nil {
		return nil, errors.New("The newest release has no installer yet.")
	}
	return &updateInfo{Version: strings.TrimPrefix(strings.TrimPrefix(r.Tag, "windows-"), "v"), Installer: in, Sums: sums, Notes: r.Body}, nil
}

// installUpdate downloads the installer, checks its SHA-256 against the release's checksum file,
// then runs it quietly and relaunches Fasty. Anything that does not match is thrown away.
func (a *app) installUpdate(u *updateInfo) error {
	if !strings.HasPrefix(u.Installer.URL, "https://github.com/fasthand-studio/FastyBrowser/releases/download/") {
		return errors.New("The installer is not hosted where Fasty expects it.")
	}
	c := &http.Client{Timeout: 10 * time.Minute}
	resp, err := c.Get(u.Sums.URL)
	if err != nil || resp.StatusCode != 200 {
		return errors.New("Could not read the checksum file.")
	}
	sb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	want := checksumFor(string(sb), u.Installer.Name)
	if want == "" {
		return errors.New("The release has no checksum for its installer.")
	}
	resp, err = c.Get(u.Installer.URL)
	if err != nil || resp.StatusCode != 200 {
		return errors.New("Could not download the installer.")
	}
	defer resp.Body.Close()
	dir, err := os.MkdirTemp("", "fasty-update-")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, u.Installer.Name)
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, cerr := copyLimited(io.MultiWriter(out, h), resp.Body, 300<<20)
	out.Close()
	if cerr != nil {
		os.RemoveAll(dir)
		return errors.New("The download was interrupted.")
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		os.RemoveAll(dir)
		return errors.New("The download did not match its checksum, so it was not installed.")
	}
	a.runOnUI(func() {
		a.saveSession()
		a.flushStores()
		cmd := exec.Command(path, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/CLOSEAPPLICATIONS", "/RELAUNCH=1")
		if err := cmd.Start(); err != nil {
			a.toast("Could not start the installer.")
			return
		}
		procPostMessageW.Call(a.hwnd, wmClose, 0, 0)
	})
	return nil
}

// autoCheckUpdate looks once a day (when allowed) and tells the user quietly if there is news.
func (a *app) autoCheckUpdate() {
	if !a.settings.AutoUpdate {
		return
	}
	go func() {
		time.Sleep(20 * time.Second)
		u, err := checkUpdate()
		if err != nil || u == nil {
			return
		}
		a.runOnUI(func() {
			a.pendingUpdate = u
			a.toast("Fasty " + u.Version + " is ready. Settings, Updates.")
		})
	}()
}
