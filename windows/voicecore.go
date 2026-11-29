package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"regexp"
	"strings"
)

// ---- Models --------------------------------------------------------------------------------------

// ModelSpec is one speech model Fasty can download (whisper.cpp, quantised). The checksum is
// checked after the download, so a damaged or swapped file is never used.
type ModelSpec struct {
	Key    string
	File   string
	URL    string
	SHA256 string
	Size   int64
}

const modelBase = "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/"

var models = []ModelSpec{
	{"en-fast", "ggml-base.en-q5_1.bin", modelBase + "ggml-base.en-q5_1.bin", "4baf70dd0d7c4247ba2b81fafd9c01005ac77c2f9ef064e00dcf195d0e2fdd2f", 59721011},
	{"en-better", "ggml-small.en-q5_1.bin", modelBase + "ggml-small.en-q5_1.bin", "bfdff4894dcb76bbf647d56263ea2a96645423f1669176f4844a1bf8e478ad30", 190098681},
	{"auto-fast", "ggml-base-q5_1.bin", modelBase + "ggml-base-q5_1.bin", "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898", 59707625},
	{"auto-better", "ggml-small-q5_1.bin", modelBase + "ggml-small-q5_1.bin", "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb", 190085487},
}

// PickModel chooses the model for a language setting ("en" or "auto") and quality ("fast" or "better").
func PickModel(lang, quality string) ModelSpec {
	l := "en"
	if lang == "auto" {
		l = "auto"
	}
	q := "fast"
	if quality == "better" {
		q = "better"
	}
	for _, m := range models {
		if m.Key == l+"-"+q {
			return m
		}
	}
	return models[0]
}

// ---- Audio ---------------------------------------------------------------------------------------

const SampleRate = 16000

// WAV packs 16 kHz mono 16-bit samples into a WAV file, which is what the speech server reads.
func WAV(samples []int16) []byte {
	var b bytes.Buffer
	n := len(samples) * 2
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+n))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, uint32(16))
	binary.Write(&b, binary.LittleEndian, uint16(1)) // PCM
	binary.Write(&b, binary.LittleEndian, uint16(1)) // mono
	binary.Write(&b, binary.LittleEndian, uint32(SampleRate))
	binary.Write(&b, binary.LittleEndian, uint32(SampleRate*2))
	binary.Write(&b, binary.LittleEndian, uint16(2))
	binary.Write(&b, binary.LittleEndian, uint16(16))
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(n))
	binary.Write(&b, binary.LittleEndian, samples)
	return b.Bytes()
}

// RMS is the loudness of a block of samples, from 0 to 1.
func RMS(s []int16) float64 {
	if len(s) == 0 {
		return 0
	}
	var sum float64
	for _, v := range s {
		f := float64(v) / 32768
		sum += f * f
	}
	return math.Sqrt(sum / float64(len(s)))
}

// ---- Speech detection ----------------------------------------------------------------------------

type VADEvent int

const (
	NoEvent VADEvent = iota
	SpeechStarted
	SpeechEnded
)

// VAD finds where speech starts and stops in a stream of microphone audio. It learns how loud the
// room is, so a quiet laptop mic and a loud USB mic both work.
type VAD struct {
	frame     int     // samples per frame (20 ms)
	noise     float64 // running estimate of the room's loudness
	inSpeech  bool
	loud      int // consecutive loud frames
	quiet     int // consecutive quiet frames while in speech
	HangMS    int // silence that ends an utterance
	StartMS   int // loudness that must last to count as speech
	frames    int
	pending   []int16
	LastLevel float64 // loudness of the latest frame
	Heard     bool    // true once anything above the floor was heard
}

func NewVAD() *VAD {
	return &VAD{frame: SampleRate / 50, noise: 0.004, HangMS: 800, StartMS: 80}
}

func (v *VAD) threshold() float64 {
	t := v.noise * 3
	if t < 0.010 {
		t = 0.010
	}
	return t
}

// Feed adds samples and returns the speech events they produced, in order.
func (v *VAD) Feed(s []int16) []VADEvent {
	v.pending = append(v.pending, s...)
	var out []VADEvent
	for len(v.pending) >= v.frame {
		f := v.pending[:v.frame]
		v.pending = v.pending[v.frame:]
		r := RMS(f)
		v.LastLevel = r
		v.frames++
		speech := r > v.threshold()
		if speech {
			v.Heard = true
		}
		if !v.inSpeech && !speech {
			v.noise += (r - v.noise) * 0.05 // learn the room while nobody speaks
		}
		if speech {
			v.loud++
			v.quiet = 0
			if !v.inSpeech && v.loud*20 >= v.StartMS {
				v.inSpeech = true
				out = append(out, SpeechStarted)
			}
		} else {
			v.loud = 0
			if v.inSpeech {
				v.quiet++
				if v.quiet*20 >= v.HangMS {
					v.inSpeech = false
					v.quiet = 0
					out = append(out, SpeechEnded)
				}
			}
		}
	}
	return out
}

func (v *VAD) InSpeech() bool { return v.inSpeech }

// ---- Transcript cleaning -------------------------------------------------------------------------

var (
	reTags   = regexp.MustCompile(`\[[^\]]*\]|\([^)]*\)|\*[^*]*\*|♪+`)
	reSpaces = regexp.MustCompile(`\s+`)
)

// Words that speech models invent from silence or noise.
var hallucinations = map[string]bool{
	"thank you": true, "thanks": true, "thank you.": true, "you": true, "bye": true, "bye.": true,
	"thanks for watching": true, "thank you for watching": true, "thank you very much": true,
	"subtitles by the amara.org community": true, "i'm sorry": true, "okay": true, "so": true, "the": true, "uh": true, "um": true, "hmm": true,
}

// CleanTranscript tidies what the speech model returned and drops what it made up. seconds is how
// long the speech was; very short speech with a stock phrase is treated as noise.
func CleanTranscript(text string, seconds float64) string {
	t := reTags.ReplaceAllString(text, " ")
	t = strings.TrimSpace(reSpaces.ReplaceAllString(t, " "))
	t = strings.Trim(t, " \"")
	low := strings.ToLower(strings.TrimRight(t, ".!?, "))
	if t == "" || low == "" {
		return ""
	}
	if hallucinations[low] && seconds < 1.4 {
		return ""
	}
	// A search does not end with a full stop.
	t = strings.TrimRight(t, ". ")
	return t
}
