package main

import (
	"encoding/binary"
	"os"
	"testing"
)

// Streams recorded sentences (FASTY_TEST_WAV_DIR holds t1.wav..t3.wav) through the voice detector in
// 100 ms pieces, after a second of room noise and followed by a second of quiet, like a live microphone.
func TestVADOnRecordedSpeech(t *testing.T) {
	dir := os.Getenv("FASTY_TEST_WAV_DIR")
	if dir == "" {
		t.Skip("no recordings")
	}
	for _, name := range []string{"t1.wav", "t2.wav", "t3.wav"} {
		raw, err := os.ReadFile(dir + string(os.PathSeparator) + name)
		if err != nil {
			t.Skip("missing " + name)
		}
		pcm := raw[44:]
		sp := make([]int16, len(pcm)/2)
		for i := range sp {
			sp[i] = int16(binary.LittleEndian.Uint16(pcm[i*2:]))
		}
		noise := func(n int) []int16 {
			o := make([]int16, n)
			for i := range o {
				o[i] = int16((i*7919)%61 - 30) // faint hiss
			}
			return o
		}
		stream := append(append(noise(SampleRate), sp...), noise(SampleRate*2)...)
		v := NewVAD()
		started, ended := false, false
		for i := 0; i < len(stream); i += SampleRate / 10 {
			j := min(i+SampleRate/10, len(stream))
			for _, ev := range v.Feed(stream[i:j]) {
				if ev == SpeechStarted {
					started = true
				}
				if ev == SpeechEnded {
					ended = true
				}
			}
		}
		if !started || !ended {
			t.Errorf("%s: started=%v ended=%v", name, started, ended)
		}
	}
}
