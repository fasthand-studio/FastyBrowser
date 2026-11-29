import * as React from "react"

/*
  Handoff Beam: a hairline of light along the bottom edge of the search box. It rests as a small warm
  point, spreads and ripples inwards while Fasty listens (its height follows your voice), and a
  shimmer travels along it while the words are turned into text. Canvas 2D only. All four moods are
  weights on one critically damped spring, so it always glides from one to the next.
*/

export type BeamPhase = "idle" | "listening" | "thinking" | "speaking"

type Spring = { x: number; v: number }

const IDX: Record<BeamPhase, number> = { idle: 0, listening: 1, thinking: 2, speaking: 3 }
const SPAN = [0.16, 0.6, 0.3, 0.5]
const BRIGHT = [0.42, 0.55, 0.85, 0.62]
const BRIGHT_GAIN = [0, 0.45, 0, 0.35]
const POINTS = 96
const RAMP = 96
const SHIMMER_S = 1.5
const SHIMMER_W = 0.22
const LISTEN_FLOOR = 0.07
const STATIC_CLOCK = 0.8

const clamp01 = (v: number) => (v < 0 ? 0 : v > 1 ? 1 : v)
const smooth = (u: number) => {
  const c = clamp01(u)
  return c * c * (3 - 2 * c)
}
const bump = (p: number) => 0.5 + 0.5 * Math.cos(2 * Math.PI * p)

function step(s: Spring, target: number, dt: number) {
  // stiffness 64, damping 16, mass 1: critically damped
  const n = Math.max(1, Math.ceil(dt / 0.008))
  const h = dt / n
  for (let i = 0; i < n; i++) {
    const a = -64 * (s.x - target) - 16 * s.v
    s.v += a * h
    s.x += s.v * h
  }
}

function rgb(hex: string): [number, number, number] {
  const n = parseInt(hex.replace("#", ""), 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

const EMBER = {
  dark: { core: ["#ec5c13", "#ff7a2e", "#ffd1a1", "#ff8a3d"], edge: ["#ec5c13", "#ff5ea8", "#ff8a3d", "#ffb36b"], glow: 1, gain: 1 },
  light: { core: ["#dc4a0c", "#e0601c", "#ec7d2e", "#d4541a"], edge: ["#dc4a0c", "#d63c86", "#d4541a", "#e8862f"], glow: 0.6, gain: 1.7 },
}

export type BeamProps = {
  phase: BeamPhase
  /** Reads the voice level, 0 to 1, on every frame. */
  level: () => number
  dark: boolean
  reach?: number
  className?: string
  children?: React.ReactNode
  radius?: number
}

export function Beam({ phase, level, dark, reach = 22, className, children, radius = 32 }: BeamProps) {
  const root = React.useRef<HTMLDivElement>(null)
  const canvas = React.useRef<HTMLCanvasElement>(null)
  const live = React.useRef({ phase, level, dark, reach })
  live.current = { phase, level, dark, reach }

  React.useEffect(() => {
    const el = root.current
    const cv = canvas.current
    if (!el || !cv) return
    const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches
    const w: Spring[] = [0, 1, 2, 3].map((i) => ({ x: i === 0 ? 1 : 0, v: 0 }))
    const env = new Float32Array(3)
    const lvl = new Float32Array(3)
    const ys = new Float32Array(POINTS + 1)
    const win = new Float32Array(POINTS + 1)
    for (let i = 0; i <= POINTS; i++) {
      const u = (i / POINTS) * 2 - 1
      const q = 1 - u * u
      win[i] = q * q
    }
    const ramp = document.createElement("canvas")
    ramp.width = RAMP
    ramp.height = 1
    const rctx = ramp.getContext("2d")!
    const rdata = rctx.createImageData(RAMP, 1)
    let clock = 0
    let shimmerT = 0
    let lastPhase: BeamPhase | null = null
    let raf = 0
    let last = performance.now()
    let visible = true
    const io = new IntersectionObserver((es) => { visible = es[0]?.isIntersecting ?? true })
    io.observe(el)

    const thickness = (i: number, shimmerAt: number) => {
      if (Number.isNaN(shimmerAt)) return 0.25 + 0.75 * Math.sqrt(win[i])
      const u = (i / POINTS) * 2 - 1
      const d = (u - shimmerAt) / SHIMMER_W
      return Math.exp(-d * d) * win[i]
    }
    const ribbon = (ctx: CanvasRenderingContext2D, x0: number, dx: number, base: number, half: number, shimmerAt: number) => {
      ctx.beginPath()
      for (let i = 0; i <= POINTS; i++) {
        const y = base - ys[i] - half * thickness(i, shimmerAt)
        if (i === 0) ctx.moveTo(x0, y)
        else ctx.lineTo(x0 + i * dx, y)
      }
      for (let i = POINTS; i >= 0; i--) ctx.lineTo(x0 + i * dx, base - ys[i] + half * thickness(i, shimmerAt))
      ctx.closePath()
      ctx.fill()
    }

    const frame = (now: number) => {
      raf = requestAnimationFrame(frame)
      const dtIn = Math.min(0.05, (now - last) / 1000)
      last = now
      if (!visible || document.hidden) return
      const L = live.current
      const cssW = el.clientWidth
      const cssH = Math.min(L.reach, el.clientHeight)
      if (cssW <= 0 || cssH <= 0) return
      const dt = reduce ? 0 : dtIn
      clock += dt
      const t = reduce ? STATIC_CLOCK : clock
      if (L.phase === "thinking" && lastPhase !== "thinking") shimmerT = 0
      lastPhase = L.phase
      const target = IDX[L.phase]
      for (let k = 0; k < 4; k++) {
        if (reduce) { w[k].x = k === target ? 1 : 0; w[k].v = 0 } else step(w[k], k === target ? 1 : 0, dt)
      }
      const wI = clamp01(w[0].x), wL = clamp01(w[1].x), wT = clamp01(w[2].x), wS = clamp01(w[3].x)

      const v = clamp01(L.level())
      const raw = [v, v * 0.8, v * 0.6]
      const smoothTau = 0.07 + 0.2 * wS
      for (let b = 0; b < 3; b++) {
        const r = raw[b] < 0.06 ? 0 : clamp01(raw[b] * 1.4)
        if (reduce) { env[b] = r; lvl[b] = r } else {
          const tau = Math.max(1, r > env[b] ? 70 : 260) / 1000
          env[b] += (r - env[b]) * (1 - Math.exp(-dtIn / tau))
          lvl[b] += (env[b] - lvl[b]) * (1 - Math.exp(-dtIn / smoothTau))
        }
      }
      const low = lvl[0], mid = lvl[1], high = lvl[2]
      const energy = clamp01(low * 0.5 + mid * 0.3 + high * 0.2)
      if (!reduce) shimmerT += dt * (0.35 + 0.65 * wT)
      const shimmerAt = reduce ? 0 : -1.4 + 2.8 * ((shimmerT / SHIMMER_S) % 1)
      const breath = reduce ? 0 : Math.sin(2 * Math.PI * 0.2 * t)

      const span = wI * SPAN[0] + wL * SPAN[1] + wT * SPAN[2] + wS * SPAN[3]
      const bright = wI * (BRIGHT[0] + 0.1 * breath) + wL * (BRIGHT[1] + BRIGHT_GAIN[1] * energy) + wT * BRIGHT[2] + wS * (BRIGHT[3] + BRIGHT_GAIN[3] * energy)
      const amp = cssH * 0.7
      const speakAmp = 0.28 + 0.72 * energy
      for (let i = 0; i <= POINTS; i++) {
        const u = (i / POINTS) * 2 - 1
        const d = Math.sqrt(u * u + 0.004)
        const listen =
          LISTEN_FLOOR * bump(1.1 * d + 0.55 * t) + low * 0.75 * bump(1.1 * d + 0.55 * t) +
          mid * 0.4 * bump(2.3 * d + 0.95 * t + 0.18 * u) + high * 0.24 * bump(3.8 * d + 1.5 * t - 0.3 * u)
        const speak = speakAmp * (0.22 + 0.5 * bump(1.25 * d - 0.62 * t) + 0.12 * bump(2.6 * d - 1.24 * t))
        const sd = (u - shimmerAt) / (SHIMMER_W * 1.6)
        const think = 0.45 * (0.12 + 0.4 * Math.exp(-sd * sd))
        ys[i] = amp * win[i] * (wL * listen + wS * speak + wT * think)
      }

      const pal = L.dark ? EMBER.dark : EMBER.light
      let cr = 0, cg = 0, cb = 0, er = 0, eg = 0, eb = 0
      for (let k = 0; k < 4; k++) {
        const wk = clamp01(w[k].x)
        const c = rgb(pal.core[k]), e = rgb(pal.edge[k])
        cr += wk * c[0]; cg += wk * c[1]; cb += wk * c[2]
        er += wk * e[0]; eg += wk * e[1]; eb += wk * e[2]
      }
      const px = rdata.data
      for (let j = 0; j < RAMP; j++) {
        const u = ((j + 0.5) / RAMP) * 2 - 1
        const d = u < 0 ? -u : u
        const m = smooth((d - 0.15) / 0.75)
        const sd = (u - shimmerAt) / SHIMMER_W
        const lift = wT * Math.exp(-sd * sd)
        const q = 1 - d * d
        const a = clamp01(bright * pal.gain * q * Math.sqrt(q) * (1 + 0.55 * lift))
        const o = j * 4
        px[o] = cr + (er - cr) * m
        px[o + 1] = cg + (eg - cg) * m
        px[o + 2] = cb + (eb - cb) * m
        px[o + 3] = a * 255
      }
      rctx.putImageData(rdata, 0, 0)

      const dpr = Math.min(window.devicePixelRatio || 1, 2)
      const bw = Math.max(1, Math.round(cssW * dpr)), bh = Math.max(1, Math.round(cssH * dpr))
      if (cv.width !== bw) cv.width = bw
      if (cv.height !== bh) cv.height = bh
      const ctx = cv.getContext("2d")
      if (!ctx) return
      ctx.setTransform(bw / cssW, 0, 0, bh / cssH, 0, 0)
      ctx.globalCompositeOperation = "source-over"
      ctx.globalAlpha = 1
      ctx.clearRect(0, 0, cssW, cssH)
      const spanPx = Math.max(8, span * cssW)
      const x0 = Math.min(cssW - spanPx, Math.max(0, 0.5 * cssW - spanPx / 2))
      const dx = spanPx / POINTS
      const base = cssH - 1
      const glow = pal.glow
      ctx.fillStyle = "#fff"
      for (let layer = 1; layer <= 3; layer++) {
        const f = layer / 3
        ctx.globalAlpha = 0.045 * glow
        ctx.beginPath()
        ctx.moveTo(x0, base)
        for (let i = 0; i <= POINTS; i++) ctx.lineTo(x0 + i * dx, base - ys[i] * f)
        ctx.lineTo(x0 + spanPx, base)
        ctx.closePath()
        ctx.fill()
      }
      ctx.globalAlpha = 0.07 * glow
      ribbon(ctx, x0, dx, base, 5.5, NaN)
      ctx.globalAlpha = 0.26 * glow
      ribbon(ctx, x0, dx, base, 2.2, NaN)
      ctx.globalAlpha = 1
      ribbon(ctx, x0, dx, base, 0.85, NaN)
      if (wT > 0.01) {
        ctx.globalAlpha = 0.5 * wT
        ribbon(ctx, x0, dx, base, 1.6, shimmerAt)
      }
      ctx.globalAlpha = 1
      ctx.globalCompositeOperation = "source-in"
      ctx.imageSmoothingEnabled = true
      ctx.drawImage(ramp, x0, 0, spanPx, cssH)
      ctx.globalCompositeOperation = "source-over"
    }
    raf = requestAnimationFrame(frame)
    return () => { cancelAnimationFrame(raf); io.disconnect() }
  }, [])

  return (
    <div ref={root} data-phase={phase} className={className} style={{ position: "relative", width: "100%", overflow: "hidden", borderRadius: radius }}>
      {children}
      <canvas ref={canvas} aria-hidden="true" style={{ position: "absolute", left: 0, right: 0, bottom: 0, width: "100%", height: reach, pointerEvents: "none", display: "block" }} />
    </div>
  )
}
