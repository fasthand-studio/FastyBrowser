declare global {
  interface Window {
    fastyPost: (o: unknown) => void
    rpc: (m: string, p?: unknown) => Promise<any>
  }
}

// Records the microphone for voice search: 16 kHz 16-bit mono, sent to the app in 100 ms pieces.
export function toBase64(bytes: Uint8Array): string {
  let s = ""
  for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(s)
}

export type Capture = { stop: () => void }

export async function startCapture(onLevel: (rms: number) => void): Promise<Capture> {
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

