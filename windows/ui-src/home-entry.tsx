import * as React from "react"
import { createRoot } from "react-dom/client"
import { Beam, type BeamPhase } from "./beam"
import { startCapture, type Capture } from "./voice-core"

/*
  The page Fasty shows when nothing is open: one search box in the middle, with the microphone.
  Type and press Enter, or press the microphone and speak. The line of light under the box follows
  your voice. Nothing else on the page.
*/

declare global {
  interface Window {
    fastyVoice: (e: { t: string; v?: string | number }) => void
  }
}

const FINAL_GRACE_MS = 450
const NO_SOUND_MS = 4500

const MicIcon = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="M12 2a3 3 0 0 0-3 3v7a3 3 0 0 0 6 0V5a3 3 0 0 0-3-3Z" /><path d="M19 10v2a7 7 0 0 1-14 0v-2" /><path d="M12 19v3" />
  </svg>
)
const StopIcon = () => (
  <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="6" y="6" width="12" height="12" rx="2.5" /></svg>
)
const ArrowIcon = () => (
  <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m5 12 7-7 7 7" /><path d="M12 19V5" />
  </svg>
)

function useDark() {
  const get = () => document.documentElement.dataset.theme === "dark"
  const [dark, setDark] = React.useState(get)
  React.useEffect(() => {
    const mo = new MutationObserver(() => setDark(get()))
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] })
    return () => mo.disconnect()
  }, [])
  return dark
}

function Home() {
  const dark = useDark()
  const [text, setText] = React.useState("")
  const [phase, setPhase] = React.useState<BeamPhase>("idle")
  const [note, setNote] = React.useState("")
  const [help, setHelp] = React.useState<"" | "sound" | "privacy">("")
  const level = React.useRef(0)
  const live = React.useRef(false)
  const engine = React.useRef("")
  const capture = React.useRef<Capture | null>(null)
  const timers = React.useRef<number[]>([])
  const heard = React.useRef("")
  const maxRms = React.useRef(0)
  const input = React.useRef<HTMLInputElement>(null)

  const clear = () => { timers.current.forEach((t) => window.clearTimeout(t)); timers.current = [] }
  const later = (fn: () => void, ms: number) => { timers.current.push(window.setTimeout(fn, ms)) }

  const stopAll = React.useCallback(() => {
    clear()
    capture.current?.stop()
    capture.current = null
    if (live.current) { live.current = false; window.rpc("voice.stop") }
    level.current = 0
  }, [])

  const go = React.useCallback((q: string) => {
    const v = q.trim()
    if (!v) return
    stopAll()
    setPhase("idle")
    window.rpc("nav", { v })
  }, [stopAll])

  const fail = React.useCallback((msg: string, h: "" | "sound" | "privacy" = "") => {
    stopAll()
    setPhase("idle")
    setNote(msg)
    setHelp(h)
    window.rpc("voice.log", { v: msg })
  }, [stopAll])

  const begin = React.useCallback(async () => {
    heard.current = ""
    maxRms.current = 0
    setNote("")
    setHelp("")
    setText("")
    live.current = true
    setPhase("listening")
    const r = await window.rpc("voice.start", {})
    if (!live.current) return
    if (r && r.needModel) {
      live.current = false
      setPhase("idle")
      setNote("Voice search needs its speech model. Open Settings, General, Voice search.")
      return
    }
    engine.current = (r && r.engine) || "sapi"
    if (engine.current === "whisper") {
      try {
        capture.current = await startCapture((rms) => {
          maxRms.current = Math.max(maxRms.current, rms)
          level.current = Math.min(1, rms * 9)
        })
      } catch (e: any) {
        const denied = e && (e.name === "NotAllowedError" || e.name === "SecurityError")
        const none = e && (e.name === "NotFoundError" || e.name === "OverconstrainedError")
        fail(
          denied ? "Windows is not letting Fasty use the microphone."
            : none ? "No microphone was found. Plug one in, or pick the right input in Windows sound settings."
              : "The microphone could not be started.",
          denied ? "privacy" : "sound",
        )
        return
      }
      later(() => {
        if (live.current && maxRms.current < 0.004 && !heard.current) fail("I cannot hear your voice. Check that your microphone is not muted.", "sound")
      }, NO_SOUND_MS)
    }
  }, [fail])

  const toggleMic = React.useCallback(() => {
    if (phase === "listening") {
      if (engine.current === "whisper") {
        setPhase("thinking")
        window.rpc("voice.stop", { flush: true })
        later(() => go(heard.current), 4500)
      } else go(heard.current)
    } else if (phase === "idle") begin()
  }, [phase, begin, go])

  React.useEffect(() => {
    window.fastyVoice = (e) => {
      if (e.t === "interim" || e.t === "final") {
        const v = String(e.v || "")
        heard.current = e.t === "final" ? (heard.current ? heard.current + " " : "") + v : heard.current
        setText(e.t === "final" ? heard.current : (heard.current ? heard.current + " " : "") + v)
        setNote("")
        setHelp("")
        if (e.t === "final") { clear(); later(() => go(heard.current), engine.current === "whisper" ? FINAL_GRACE_MS : 1700) }
      } else if (e.t === "error") fail(String(e.v || "Voice search failed."))
    }
    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === "Escape" && live.current) { stopAll(); setPhase("idle") }
    }
    window.addEventListener("keydown", onKey)
    input.current?.focus()
    return () => { window.removeEventListener("keydown", onKey); stopAll() }
  }, [])

  const c = dark
    ? { surface: "#121212", border: "#262626", text: "#ededed", soft: "rgba(237,237,237,.5)", btn: "#202020", btnText: "rgba(237,237,237,.72)", shadow: "0 14px 20px -6px rgba(0,0,0,.45)" }
    : { surface: "#ffffff", border: "#e4e4e4", text: "#171717", soft: "rgba(23,23,23,.45)", btn: "#f1f1f1", btnText: "rgba(23,23,23,.7)", shadow: "0 14px 20px -8px rgba(0,0,0,.12)" }
  const listening = phase === "listening"
  const round: React.CSSProperties = {
    width: 40, height: 40, flex: "none", display: "grid", placeItems: "center", borderRadius: 999, border: 0, cursor: "pointer",
    background: c.btn, color: c.btnText, padding: 0,
  }

  return (
    <div style={{ width: "min(560px, calc(100vw - 48px))" }}>
      <div style={{ boxShadow: c.shadow, borderRadius: 32 }}>
        <Beam phase={phase} level={() => level.current} dark={dark}>
          <form
            onSubmit={(e) => { e.preventDefault(); go(text) }}
            style={{ display: "flex", alignItems: "center", gap: 8, height: 64, padding: "8px 8px 8px 22px", borderRadius: 32, background: c.surface, border: `1px solid ${c.border}`, boxSizing: "border-box" }}
          >
            <input
              ref={input}
              value={text}
              onChange={(e) => setText(e.target.value)}
              aria-label="Search or type an address"
              placeholder={listening ? "Listening…" : "Search or type an address"}
              autoComplete="off"
              spellCheck={false}
              style={{ flex: 1, minWidth: 0, border: 0, outline: 0, background: "transparent", font: "inherit", fontSize: 15, color: c.text }}
            />
            <button type="button" onClick={toggleMic} aria-label={listening ? "Stop listening" : "Search by voice"} aria-pressed={listening} style={{ ...round, background: listening ? c.text : c.btn, color: listening ? c.surface : c.btnText }}>
              {listening ? <StopIcon /> : <MicIcon />}
            </button>
            <button type="submit" aria-label="Search" style={round}><ArrowIcon /></button>
          </form>
        </Beam>
      </div>
      <p role={note ? "alert" : "status"} style={{ margin: "14px 0 0", minHeight: 20, textAlign: "center", fontSize: 13, color: note ? (dark ? "#f28b82" : "#b3261e") : c.soft }}>
        {note || (phase === "thinking" ? "Turning your words into text…" : "")}
        {help && (
          <>
            {" "}
            <button type="button" onClick={() => window.rpc("openuri", { uri: help === "privacy" ? "ms-settings:privacy-microphone" : "ms-settings:sound" })} style={{ font: "inherit", color: dark ? "#78aeed" : "#3584e4", background: "transparent", border: 0, cursor: "pointer", padding: 0 }}>
              {help === "privacy" ? "Open privacy settings" : "Open sound settings"}
            </button>
          </>
        )}
      </p>
    </div>
  )
}

createRoot(document.getElementById("home")!).render(<Home />)
