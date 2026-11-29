//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// Voice search uses whisper.cpp (MIT), an open speech-to-text model that runs on this PC. The page
// records the microphone (getUserMedia works for Fasty's own pages), sends 16 kHz audio here, and
// this code finds where you start and stop talking and asks a local whisper server for the words.
// Nothing leaves the computer except the one-time model download, which is checked against a
// pinned SHA-256.

// whisperDir is where whisper-server.exe and its libraries live: next to fasty.exe, or a folder
// named by FASTY_WHISPER_DIR (development and tests).
func whisperDir() string {
	if d := os.Getenv("FASTY_WHISPER_DIR"); d != "" {
		return d
	}
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "whisper")
}

func whisperAvailable() bool {
	if os.Getenv("FASTY_NO_WHISPER") != "" { // the self-test drives the page with scripted words
		return false
	}
	_, err := os.Stat(filepath.Join(whisperDir(), "whisper-server.exe"))
	return err == nil
}

func modelDir() string {
	if d := os.Getenv("FASTY_VOICE_MODELS"); d != "" {
		return d
	}
	local := os.Getenv("LocalAppData")
	if local == "" {
		local, _ = os.UserConfigDir()
	}
	return filepath.Join(local, "FastyBrowser", "voice")
}

// bundledModel is the copy that comes with the installer (whisper\models next to fasty.exe), so the
// default English model needs no download.
func bundledModel(m ModelSpec) string {
	p := filepath.Join(whisperDir(), "models", m.File)
	if fi, err := os.Stat(p); err == nil && fi.Size() == m.Size {
		return p
	}
	return ""
}

func modelPath(m ModelSpec) string {
	if p := bundledModel(m); p != "" {
		return p
	}
	return filepath.Join(modelDir(), m.File)
}

// modelReady is true when the model file is there with the right size. Its checksum was verified
// when it was downloaded, or at build time for the bundled one.
func modelReady(m ModelSpec) bool {
	fi, err := os.Stat(modelPath(m))
	return err == nil && fi.Size() == m.Size
}

// ---- The server ----------------------------------------------------------------------------------

type whisperServer struct {
	cmd  *exec.Cmd
	port int
	spec ModelSpec
	lang string
}

var wsrv *whisperServer

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// ensureServer starts (or reuses) the whisper server for a model and language. It blocks until the
// server answers, so call it off the UI thread.
func ensureServer(spec ModelSpec, lang string) (*whisperServer, error) {
	if wsrv != nil && wsrv.spec.Key == spec.Key && wsrv.lang == lang && wsrv.cmd.ProcessState == nil {
		return wsrv, nil
	}
	stopServer()
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	threads := runtime.NumCPU() / 2
	if threads < 2 {
		threads = 2
	}
	if threads > 8 {
		threads = 8
	}
	l := "en"
	if lang == "auto" {
		l = "auto"
	}
	cmd := exec.Command(filepath.Join(whisperDir(), "whisper-server.exe"),
		"-m", modelPath(spec), "--host", "127.0.0.1", "--port", fmt.Sprint(port), "-t", fmt.Sprint(threads), "-l", l, "-nt")
	cmd.Dir = whisperDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &whisperServer{cmd: cmd, port: port, spec: spec, lang: lang}
	go func() { _ = cmd.Wait() }()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		if cmd.ProcessState != nil {
			return nil, errors.New("the speech engine stopped while starting")
		}
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 300*time.Millisecond)
		if err == nil {
			c.Close()
			wsrv = s
			return s, nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	_ = cmd.Process.Kill()
	return nil, errors.New("the speech engine did not start in time")
}

func stopServer() {
	if wsrv != nil && wsrv.cmd != nil && wsrv.cmd.Process != nil {
		_ = wsrv.cmd.Process.Kill()
	}
	wsrv = nil
}

// transcribe sends audio to the server and returns the words.
func (s *whisperServer) transcribe(samples []int16) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "speech.wav")
	fw.Write(WAV(samples))
	_ = mw.WriteField("response_format", "json")
	_ = mw.WriteField("temperature", "0.0")
	_ = mw.Close()
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/inference", s.port), &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := (&http.Client{Timeout: 40 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("speech engine answered %d", resp.StatusCode)
	}
	var out struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", errors.New("speech engine sent something unreadable")
	}
	return out.Text, nil
}

// ---- Model download ------------------------------------------------------------------------------

// downloadModel fetches a model over HTTPS to a temporary file, checks size and SHA-256, and only
// then puts it in place. progress is called with 0 to 100.
func downloadModel(spec ModelSpec, progress func(pct int)) error {
	if err := os.MkdirAll(modelDir(), 0o700); err != nil {
		return err
	}
	tmp := modelPath(spec) + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		out.Close()
		if !ok {
			os.Remove(tmp)
		}
	}()
	resp, err := (&http.Client{Timeout: 30 * time.Minute}).Get(spec.URL)
	if err != nil {
		return fmt.Errorf("could not reach the download server: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("the download server answered %d", resp.StatusCode)
	}
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var done int64
	last := -1
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			h.Write(buf[:n])
			done += int64(n)
			if done > spec.Size+1<<20 {
				return errors.New("the download is bigger than expected")
			}
			if pct := int(done * 100 / spec.Size); pct != last && progress != nil {
				last = pct
				progress(pct)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if done != spec.Size {
		return fmt.Errorf("the download is incomplete (%d of %d bytes)", done, spec.Size)
	}
	if hex.EncodeToString(h.Sum(nil)) != spec.SHA256 {
		return errors.New("the downloaded file does not match its checksum, so it was discarded")
	}
	out.Close()
	if err := os.Rename(tmp, modelPath(spec)); err != nil {
		return err
	}
	ok = true
	return nil
}

// ---- A listening session ---------------------------------------------------------------------------

// wSession is one use of voice search. Everything here runs on the UI thread; decoding runs in
// goroutines and comes back through runOnUI.
type wSession struct {
	s        *sink
	srv      *whisperServer
	vad      *VAD
	pre      []int16 // the last half second before speech was noticed
	buf      []int16 // the current utterance
	speaking bool
	voiced   int // samples counted as speech
	got      int // samples received from the page, speech or not
	busy     bool
	lastTry  time.Time
	started  time.Time
	finished bool
	heard    bool
}

const (
	preRoll     = SampleRate / 2
	interimGap  = 900 * time.Millisecond
	maxUtter    = SampleRate * 25
	noSpeechFor = 10 * time.Second
)

func (a *app) beginWhisper(s *sink, spec ModelSpec, lang string) {
	a.stopVoice()
	ws := &wSession{s: s, vad: NewVAD(), started: time.Now()}
	a.wsess = ws
	go func() {
		srv, err := ensureServer(spec, lang)
		a.runOnUI(func() {
			if a.wsess != ws {
				return
			}
			if err != nil {
				a.voiceTo(s, voiceEvent{T: "error", V: "Could not start the speech engine: " + err.Error()})
				a.wsess = nil
				return
			}
			ws.srv = srv
			ws.started = time.Now()
			a.voiceTo(s, voiceEvent{T: "ready", L: lang})
		})
	}()
}

// whisperAudio takes a block of 16 kHz mono audio from the page.
func (a *app) whisperAudio(b64 string) {
	ws := a.wsess
	if ws == nil || ws.finished || ws.srv == nil {
		return
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) < 2 {
		return
	}
	samples := make([]int16, len(raw)/2)
	for i := range samples {
		samples[i] = int16(binary.LittleEndian.Uint16(raw[i*2:]))
	}
	ws.got += len(samples)
	for _, ev := range ws.vad.Feed(samples) {
		switch ev {
		case SpeechStarted:
			ws.speaking = true
			ws.buf = append(ws.buf[:0], ws.pre...)
		case SpeechEnded:
			ws.speaking = false
			a.whisperFinal(ws)
		}
	}
	if ws.speaking {
		ws.buf = append(ws.buf, samples...)
		ws.voiced += len(samples)
		if len(ws.buf) > maxUtter {
			ws.speaking = false
			a.whisperFinal(ws)
			return
		}
		if !ws.busy && time.Since(ws.lastTry) > interimGap && len(ws.buf) > SampleRate*6/10 {
			a.whisperDecode(ws, false)
		}
	} else {
		ws.pre = append(ws.pre, samples...)
		if len(ws.pre) > preRoll {
			ws.pre = ws.pre[len(ws.pre)-preRoll:]
		}
		if !ws.heard && !ws.vad.Heard && time.Since(ws.started) > noSpeechFor && !ws.finished {
			ws.finished = true
			a.voiceTo(ws.s, voiceEvent{T: "error", V: "I did not hear anything. Check that your microphone is on and is the default input in Windows."})
		}
	}
}

func (a *app) whisperDecode(ws *wSession, final bool) {
	ws.busy = true
	ws.lastTry = time.Now()
	audio := append([]int16(nil), ws.buf...)
	if len(audio) > maxUtter {
		audio = audio[len(audio)-maxUtter:]
	}
	secs := float64(ws.voiced) / SampleRate
	srv := ws.srv
	go func() {
		text, err := srv.transcribe(audio)
		a.runOnUI(func() {
			ws.busy = false
			if a.wsess != ws || ws.finished {
				return
			}
			if err != nil {
				log.Println("voice: transcribe:", err)
				if final {
					ws.finished = true
					a.voiceTo(ws.s, voiceEvent{T: "error", V: "The speech engine failed: " + err.Error()})
				}
				return
			}
			clean := CleanTranscript(text, secs)
			if final {
				ws.finished = true
				if clean == "" {
					a.voiceTo(ws.s, voiceEvent{T: "error", V: "I could not make out any words. Try again, a little closer to the microphone."})
					return
				}
				ws.heard = true
				a.voiceTo(ws.s, voiceEvent{T: "final", V: clean})
				return
			}
			if clean != "" {
				ws.heard = true
				a.voiceTo(ws.s, voiceEvent{T: "interim", V: clean})
			}
		})
	}()
}

func (a *app) whisperFinal(ws *wSession) {
	if ws.finished {
		return
	}
	if ws.voiced < SampleRate*3/10 { // too short to be words: wait for the next try
		ws.buf = ws.buf[:0]
		ws.voiced = 0
		return
	}
	a.whisperDecode(ws, true)
}

// whisperFlush is the stop button: decode what has been said so far.
func (a *app) whisperFlush() {
	ws := a.wsess
	if ws == nil || ws.finished || ws.srv == nil {
		return
	}
	if ws.voiced >= SampleRate*3/10 {
		ws.speaking = false
		a.whisperDecode(ws, true)
	}
}

func (a *app) endWhisper() {
	if a.wsess != nil {
		a.wsess.finished = true
		a.wsess = nil
	}
}

func modelNote(spec ModelSpec) string {
	return fmt.Sprintf("%s (%d MB)", strings.TrimSuffix(spec.File, ".bin"), spec.Size/(1<<20))
}

// ---- Calls from the voice screen -----------------------------------------------------------------

type voiceStatus struct {
	Engine string `json:"engine"` // whisper | sapi
	Ready  bool   `json:"ready"`
	Model  string `json:"model"`
	SizeMB int64  `json:"sizeMB"`
}

func (a *app) currentModel() ModelSpec {
	return PickModel(a.settings.VoiceLang, a.settings.VoiceQuality)
}

func (a *app) voiceStatus() voiceStatus {
	if !whisperAvailable() {
		return voiceStatus{Engine: "sapi", Ready: true, Model: "Windows speech recognizer"}
	}
	m := a.currentModel()
	return voiceStatus{Engine: "whisper", Ready: modelReady(m), Model: modelNote(m), SizeMB: m.Size / (1 << 20)}
}

// voiceBegin starts listening. It answers which engine the page should feed: "whisper" means the
// page records the microphone and sends audio; "sapi" means the Windows recognizer listens itself.
func (a *app) voiceBegin(s *sink) map[string]any {
	st := a.voiceStatus()
	log.Printf("voice: engine=%s ready=%v model=%q", st.Engine, st.Ready, st.Model)
	if st.Engine == "sapi" {
		a.startVoice(s, "en-US")
		return map[string]any{"engine": "sapi"}
	}
	if !st.Ready {
		return map[string]any{"engine": "whisper", "needModel": true, "sizeMB": st.SizeMB, "model": st.Model}
	}
	a.beginWhisper(s, a.currentModel(), a.settings.VoiceLang)
	return map[string]any{"engine": "whisper"}
}

// voiceDownload gets the model the settings ask for, reporting progress to the page.
func (a *app) voiceDownload(s *sink, m pageMsg) {
	spec := a.currentModel()
	go func() {
		last := -5
		err := downloadModel(spec, func(pct int) {
			if pct-last >= 2 || pct == 100 {
				last = pct
				a.runOnUI(func() { a.voiceTo(s, voiceEvent{T: "download", V: pct}) })
			}
		})
		a.runOnUI(func() {
			if err != nil {
				a.rpcReply(s, m, map[string]any{"error": err.Error()})
				return
			}
			a.rpcReply(s, m, map[string]any{"ok": true})
		})
	}()
}
