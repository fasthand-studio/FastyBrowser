package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func tone(ms int, amp float64) []int16 {
	n := SampleRate * ms / 1000
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(amp * 32767 * math.Sin(2*math.Pi*220*float64(i)/SampleRate))
	}
	return out
}

func silence(ms int, amp float64) []int16 { // low noise
	n := SampleRate * ms / 1000
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(amp * 32767 * math.Sin(float64(i)*1.3))
	}
	return out
}

func TestVADFindsSpeechInQuietAndLoudRooms(t *testing.T) {
	for _, tc := range []struct {
		name  string
		noise float64
		voice float64
	}{{"quiet laptop mic", 0.001, 0.05}, {"loud usb mic", 0.01, 0.25}} {
		v := NewVAD()
		var ev []VADEvent
		ev = append(ev, v.Feed(silence(1200, tc.noise))...)
		if len(ev) != 0 {
			t.Fatalf("%s: noise alone must not start speech: %v", tc.name, ev)
		}
		ev = append(ev, v.Feed(tone(1200, tc.voice))...)
		if len(ev) != 1 || ev[0] != SpeechStarted || !v.InSpeech() {
			t.Fatalf("%s: speech should start: %v", tc.name, ev)
		}
		ev = ev[:0]
		ev = append(ev, v.Feed(silence(600, tc.noise))...)
		if len(ev) != 0 {
			t.Fatalf("%s: a short pause is not the end: %v", tc.name, ev)
		}
		ev = append(ev, v.Feed(silence(600, tc.noise))...)
		if len(ev) != 1 || ev[0] != SpeechEnded || v.InSpeech() {
			t.Fatalf("%s: speech should end after the pause: %v", tc.name, ev)
		}
	}
}

func TestVADIgnoresClicks(t *testing.T) {
	v := NewVAD()
	v.Feed(silence(1000, 0.002))
	if ev := v.Feed(tone(40, 0.5)); len(ev) != 0 { // a 40 ms click
		t.Fatalf("a click is not speech: %v", ev)
	}
}

func TestWAVHeader(t *testing.T) {
	w := WAV([]int16{1, -2, 3})
	if string(w[:4]) != "RIFF" || string(w[8:12]) != "WAVE" || len(w) != 44+6 {
		t.Fatalf("bad wav: %d bytes", len(w))
	}
	if binary.LittleEndian.Uint32(w[24:]) != SampleRate || binary.LittleEndian.Uint16(w[22:]) != 1 || binary.LittleEndian.Uint16(w[34:]) != 16 {
		t.Fatal("format fields")
	}
	if binary.LittleEndian.Uint32(w[40:]) != 6 {
		t.Fatal("data size")
	}
}

func TestCleanTranscript(t *testing.T) {
	cases := []struct {
		in      string
		seconds float64
		want    string
	}{
		{" Search for cheap flights to London.\n", 2.5, "Search for cheap flights to London"},
		{"[BLANK_AUDIO]", 2, ""},
		{"(music)", 2, ""},
		{" Thank you.", 0.6, ""},
		{" Thank you.", 3.0, "Thank you"}, // really said, over a long phrase
		{"How to make biryani at home  ", 2, "How to make biryani at home"},
		{"what is 2 + 2?", 2, "what is 2 + 2?"},
		{"", 1, ""},
		{"♪ ♪", 2, ""},
	}
	for _, c := range cases {
		if got := CleanTranscript(c.in, c.seconds); got != c.want {
			t.Errorf("CleanTranscript(%q, %.1f) = %q, want %q", c.in, c.seconds, got, c.want)
		}
	}
}

func TestPickModel(t *testing.T) {
	if m := PickModel("en", "fast"); m.File != "ggml-base.en-q5_1.bin" {
		t.Errorf("%+v", m)
	}
	if m := PickModel("auto", "better"); m.File != "ggml-small-q5_1.bin" || len(m.SHA256) != 64 {
		t.Errorf("%+v", m)
	}
	if m := PickModel("zz", "??"); m.Key != "en-fast" {
		t.Errorf("unknown settings fall back: %+v", m)
	}
	for _, m := range models {
		if len(m.SHA256) != 64 || m.Size < 50_000_000 {
			t.Errorf("model %s is missing its checksum or size", m.Key)
		}
	}
}
