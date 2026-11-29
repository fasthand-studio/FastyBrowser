import * as React from "react"
import { createRoot } from "react-dom/client"
import { DictationDune } from "./dictation-dune"

/*
  Voice search for Fasty on Windows. The animation is Dictation Dune.

  The page records the microphone (getUserMedia), turns it into 16 kHz audio and sends it to the
  app, which runs the open Whisper speech model on this PC and answers with the words:
  {t: "ready" | "interim" | "final" | "error" | "download" | "level" | "end"} through
  window.fastyVoice. If the Whisper files are missing the app falls back to the speech recognizer
  built into Windows, which listens to the microphone itself and sends the same events.
*/

declare global {
  interface Window {
    fastyVoice: (e: VoiceEvent) => void
    fastyPost: (o: unknown) => void
    rpc: (m: string, p?: unknown) => Promise<any>
    FastyVoice: { mount: (el: HTMLElement, o: OpenOptions) => void; close: () => void }
  }
}

type VoiceEvent = { t: string; v?: string | number; lang?: string }
type OpenOptions = { auto?: boolean; dark: boolean; onSubmit: (text: string) => void; onCancel: () => void }

const SILENCE_MS = 1700 // Windows recognizer only: stop this long after the last word
const FINAL_GRACE_MS = 450 // Whisper: it already waited for a pause, so a short beat is enough
const STOP_WAIT_MS = 4500 // after pressing stop, wait this long for the last words
const NO_SOUND_MS = 4500 // tell the user if the microphone is silent this long

const join = (a: string, b: string) => (a && b ? a + " " + b : a || b)

function toBase64(bytes: Uint8Array): string {
  let s = ""
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(s)
}

type Capture = { stop: () => void }

// Records the microphone as 16 kHz 16-bit mono and sends it to the app in 100 ms pieces.
async function startCapture(onLevel: (rms: number) => void): Promise<Capture> {
  const stream = await navigator.mediaDevices.getUserMedia({
    audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
  })
  const dlog = (v: string) => window.rpc("voice.log", { v })
  dlog("microphone open: " + stream.getAudioTracks().map((x) => x.label).join(","))
  const ctx = new AudioContext({ sampleRate: 16000 })
  await ctx.audioWorklet.addModule("pcm-worklet.js")
  dlog("audio worklet ready, context " + ctx.state + " at " + ctx.sampleRate + " Hz")
  if (ctx.state === "suspended") await ctx.resume()
  const src = ctx.createMediaStreamSource(stream)
  const node = new AudioWorkletNode(ctx, "pcm", { numberOfInputs: 1, numberOfOutputs: 0 })
  let acc = new Float32Array(1600)
  let n = 0
  node.port.onmessage = (ev: MessageEvent<Float32Array>) => {
    const f = ev.data
    for (let i = 0; i < f.length; i++) {
      acc[n++] = f[i]
      if (n === acc.length) {
        const pcm = new Int16Array(n)
        let sum = 0
        for (let k = 0; k < n; k++) {
          const v = Math.max(-1, Math.min(1, acc[k]))
          pcm[k] = v < 0 ? v * 32768 : v * 32767
          sum += v * v
        }
        n = 0
        onLevel(Math.sqrt(sum / pcm.length))
        window.fastyPost({ a: "rpc", id: 0, m: "voice.audio", p: { b: toBase64(new Uint8Array(pcm.buffer)) } })
      }
    }
  }
  src.connect(node)
  return {
    stop() {
      try { node.disconnect(); src.disconnect() } catch { /* already gone */ }
      stream.getTracks().forEach((t) => t.stop())
      void ctx.close()
    },
  }
}

function VoiceApp({ auto, dark, onSubmit, onCancel }: OpenOptions) {
  const [listening, setListening] = React.useState(false)
  const [text, setText] = React.useState("")
  const [level, setLevel] = React.useState(0)
  const [error, setError] = React.useState("")
  const [help, setHelp] = React.useState<"" | "sound" | "privacy">("")
  const [need, setNeed] = React.useState<null | { sizeMB: number; model: string }>(null)
  const [pct, setPct] = React.useState<number | null>(null)
  const [thinking, setThinking] = React.useState(false)
  const finals = React.useRef("")
  const interim = React.useRef("")
  const live = React.useRef(false)
  const engine = React.useRef("")
  const capture = React.useRef<Capture | null>(null)
  const timers = React.useRef<number[]>([])
  const maxRms = React.useRef(0)
  const startedAt = React.useRef(0)
  const submitted = React.useRef(false)

  const clearTimers = () => { timers.current.forEach((t) => window.clearTimeout(t)); timers.current = [] }
  const later = (fn: () => void, ms: number) => { const id = window.setTimeout(fn, ms); timers.current.push(id); return id }

  const teardown = React.useCallback(() => {
    clearTimers()
    capture.current?.stop()
    capture.current = null
    if (live.current) { live.current = false; window.rpc("voice.stop") }
    setListening(false)
    setLevel(0)
  }, [])

  const finish = React.useCallback(
    (t: string) => {
      if (submitted.current) return
      submitted.current = true
      teardown()
      setThinking(false)
      const q = t.trim()
      if (q) onSubmit(q)
      else onCancel()
    },
    [onSubmit, onCancel, teardown],
  )

  const fail = React.useCallback((msg: string, h: "" | "sound" | "privacy" = "") => {
    clearTimers()
    capture.current?.stop()
    capture.current = null
    live.current = false
    setListening(false)
    setThinking(false)
    setLevel(0)
    setError(msg)
    setHelp(h)
    window.rpc("voice.log", { v: msg })
  }, [])

  const begin = React.useCallback(async () => {
    finals.current = ""
    interim.current = ""
    submitted.current = false
    maxRms.current = 0
    setText("")
    setError("")
    setHelp("")
    setNeed(null)
    setThinking(false)
    live.current = true
    setListening(true)
    startedAt.current = Date.now()
    const r = await window.rpc("voice.start", {})
    if (!live.current) return
    if (r && r.needModel) {
      live.current = false
      setListening(false)
      setNeed({ sizeMB: r.sizeMB, model: r.model })
      return
    }
    engine.current = (r && r.engine) || "sapi"
    if (engine.current === "whisper") {
      try {
        capture.current = await startCapture((rms) => {
          maxRms.current = Math.max(maxRms.current, rms)
          setLevel(Math.min(1, rms * 9))
        })
      } catch (e: any) {
        const denied = e && (e.name === "NotAllowedError" || e.name === "SecurityError")
        const none = e && (e.name === "NotFoundError" || e.name === "OverconstrainedError")
        fail(
          denied
            ? "Windows is not letting Fasty use the microphone. Turn on microphone access for desktop apps in Windows privacy settings."
            : none
              ? "No microphone was found. Plug one in, or pick the right input in Windows sound settings."
              : "The microphone could not be started: " + (e && e.message ? e.message : e),
          denied ? "privacy" : "sound",
        )
        return
      }
      later(() => {
        if (live.current && maxRms.current < 0.004 && !finals.current && !interim.current) {
          fail("I cannot hear your voice. Check that your microphone is not muted, and that Windows is using the right one as its input.", "sound")
        }
      }, NO_SOUND_MS)
    }
  }, [fail])

  const stopPressed = React.useCallback(() => {
    if (!live.current) return
    if (engine.current === "whisper") {
      setThinking(true)
      window.rpc("voice.stop", { flush: true })
      later(() => finish(join(finals.current, interim.current)), STOP_WAIT_MS)
    } else finish(join(finals.current, interim.current))
  }, [finish])

  const download = React.useCallback(async () => {
    setPct(0)
    setError("")
    const r = await window.rpc("voice.download")
    setPct(null)
    if (r && r.error) { setError(r.error); return }
    setNeed(null)
    begin()
  }, [begin])

  React.useEffect(() => {
    window.fastyVoice = (e) => {
      if ((e.t === "interim" || e.t === "final") && !submitted.current) {
        // hearing words means we are listening, whatever an earlier "end" or "error" said
        live.current = true
        setListening(true)
        setError("")
        setHelp("")
      }
      if (e.t === "interim") {
        interim.current = String(e.v || "")
        setText(join(finals.current, interim.current))
        if (engine.current === "sapi") { clearTimers(); later(() => finish(join(finals.current, interim.current)), SILENCE_MS) }
      } else if (e.t === "final") {
        finals.current = join(finals.current, String(e.v || ""))
        interim.current = ""
        setText(finals.current)
        clearTimers()
        later(() => finish(finals.current), engine.current === "whisper" ? FINAL_GRACE_MS : SILENCE_MS)
      } else if (e.t === "level") setLevel(Math.min(1, Number(e.v || 0) * 2.2))
      else if (e.t === "download") setPct(Number(e.v || 0))
      else if (e.t === "error") fail(String(e.v || "Voice search failed."))
      else if (e.t === "end") { if (live.current && engine.current === "sapi") { live.current = false; setListening(false) } }
    }
    const onKey = (ev: KeyboardEvent) => { if (ev.key === "Escape") { teardown(); onCancel() } }
    window.addEventListener("keydown", onKey)
    if (auto) begin()
    return () => { window.removeEventListener("keydown", onKey); teardown() }
  }, [])

  const c = dark
    ? { color: "#ededed", muted: "#949494", surface: "#1e1e1e", border: "#333333", buttonColor: "#343434" }
    : { color: "#171717", muted: "#8c8c8c", surface: "#ffffff", border: "#e8e8e8", buttonColor: "#ececec" }
  const link: React.CSSProperties = { font: "inherit", fontSize: 13, color: dark ? "#78aeed" : "#3584e4", background: "transparent", border: 0, cursor: "pointer", padding: "4px 8px" }
  const status = error
    ? error
    : thinking
      ? "Turning your words into text…"
      : listening
        ? "Speak now. It searches when you pause."
        : "Speech is turned into text on this PC. Nothing is sent anywhere."

  return (
    <div style={{ display: "grid", justifyItems: "center", gap: 10 }}>
      <DictationDune
        look="glyphs"
        value={text}
        listening={listening}
        processing={thinking}
        level={level}
        onStart={begin}
        onStop={stopPressed}
        placeholder="Press the mic and say what to search"
        listeningLabel="Listening..."
        processingLabel="working"
        ariaLabel="Voice search"
        {...c}
        style={{ width: "100%", height: 280, minHeight: 0 }}
      />
      {need && pct === null && (
        <div style={{ textAlign: "center", fontSize: 13, color: c.muted, maxWidth: 520 }}>
          Voice search needs a speech model ({need.model}). It downloads once, then works without internet.
          <div><button onClick={download} style={{ ...link, fontWeight: 600 }}>Download {need.sizeMB} MB</button></div>
        </div>
      )}
      {pct !== null && <p style={{ margin: 0, fontSize: 13, color: c.muted }}>Downloading the speech model… {pct}%</p>}
      <p role={error ? "alert" : "status"} style={{ margin: 0, minHeight: 20, maxWidth: 560, textAlign: "center", fontSize: 13, color: error ? (dark ? "#f28b82" : "#b3261e") : c.muted }}>
        {status}
      </p>
      {help && (
        <div>
          <button style={link} onClick={() => window.rpc("openuri", { uri: help === "privacy" ? "ms-settings:privacy-microphone" : "ms-settings:sound" })}>
            {help === "privacy" ? "Open microphone privacy settings" : "Open sound settings"}
          </button>
          <button style={link} onClick={begin}>Try again</button>
        </div>
      )}
      <button onClick={() => { teardown(); onCancel() }} style={{ ...link, color: c.muted }}>
        Cancel (Esc)
      </button>
    </div>
  )
}

let root: ReturnType<typeof createRoot> | null = null

// The pop-up hands over a container; the animation renders inside it.
window.FastyVoice = {
  mount(el, o) {
    window.FastyVoice.close()
    root = createRoot(el)
    root.render(<VoiceApp {...o} />)
  },
  close() {
    root?.unmount()
    root = null
  },
}
