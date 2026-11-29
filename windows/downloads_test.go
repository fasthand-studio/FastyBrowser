package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestListDownloads(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name string, age time.Duration) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, now.Add(-age), now.Add(-age))
	}
	write("new.pdf", time.Minute)
	write("older.zip", 2*time.Hour)
	write("big.iso.crdownload", 10*time.Second)
	write("ancient.txt", 90*24*time.Hour)
	write("desktop.ini", time.Second)
	write(".hidden", time.Second)
	_ = os.Mkdir(filepath.Join(dir, "folder"), 0o700)

	got := ListDownloads(dir, now, 30*24*time.Hour, 10)
	if len(got) != 3 {
		t.Fatalf("want 3 recent files, got %+v", got)
	}
	if got[0].Name != "big.iso" || !got[0].Busy {
		t.Errorf("the running download leads, with its temp suffix removed: %+v", got[0])
	}
	if got[1].Name != "new.pdf" || got[2].Name != "older.zip" {
		t.Errorf("newest first: %+v", got)
	}
	if CountBusy(dir) != 1 {
		t.Error("CountBusy")
	}
	if len(ListDownloads(dir, now, 30*24*time.Hour, 2)) != 2 {
		t.Error("limit")
	}
}

func TestInsideDirAndRisky(t *testing.T) {
	dir := t.TempDir()
	if !InsideDir(dir, filepath.Join(dir, "a.txt")) {
		t.Error("a file in the folder is inside")
	}
	if InsideDir(dir, filepath.Join(dir, "..", "a.txt")) || InsideDir(dir, filepath.Join(dir, "sub", "a.txt")) {
		t.Error("paths outside the folder, or in a subfolder, are not accepted")
	}
	for _, n := range []string{"setup.EXE", "run.ps1", "a.lnk", "x.msi", "y.JS"} {
		if !IsRisky(n) {
			t.Errorf("%s should not be launched by a click", n)
		}
	}
	for _, n := range []string{"photo.jpg", "doc.pdf", "archive.zip", "notes.txt"} {
		if IsRisky(n) {
			t.Errorf("%s is fine to open", n)
		}
	}
}
