// Passes the microphone's audio blocks (128 samples each) to the page, which packs them for the speech engine.
class PCM extends AudioWorkletProcessor {
  process(inputs) {
    const ch = inputs[0] && inputs[0][0];
    if (ch && ch.length) this.port.postMessage(ch.slice(0));
    return true;
  }
}
registerProcessor('pcm', PCM);
