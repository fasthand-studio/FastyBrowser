//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"
)

// Runs the real speech engine on a recorded sentence. It is skipped unless the engine and a model are
// installed (set FASTY_WHISPER_DIR, FASTY_VOICE_MODELS and FASTY_TEST_WAV to run it).
func TestWhisperTranscribesRecording(t *testing.T) {
	wav := os.Getenv("FASTY_TEST_WAV")
	if wav == "" || !whisperAvailable() {
		t.Skip("speech engine, model or recording not available")
	}
	spec := PickModel("en", "fast")
	if !modelReady(spec) {
		t.Skip("model not downloaded")
	}
	raw, err := os.ReadFile(filepath.Clean(wav))
	if err != nil || len(raw) < 100 {
		t.Skip("no recording")
	}
	pcm := raw[44:]
	samples := unsafe.Slice((*int16)(unsafe.Pointer(&pcm[0])), len(pcm)/2)
	srv, err := ensureServer(spec, "en")
	if err != nil {
		t.Fatal(err)
	}
	defer stopServer()
	got, err := srv.transcribe(samples)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.ToLower(os.Getenv("FASTY_TEST_WORDS"))
	if want != "" && !strings.Contains(strings.ToLower(got), want) {
		t.Fatalf("heard %q, expected it to contain %q", got, want)
	}
	t.Logf("heard: %q", got)
}
