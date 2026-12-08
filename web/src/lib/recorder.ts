const MAX_SECS = 60;

function pickMime() {
  for (const m of ['audio/webm;codecs=opus', 'audio/mp4', 'audio/webm']) {
    if (MediaRecorder.isTypeSupported(m)) return m;
  }
  return '';
}

export interface Clip {
  audio: string; // base64
  mime: string;
  secs: number;
}

/** Hold-to-talk recorder: start() on press, stop() on release. */
export class Recorder {
  private rec: MediaRecorder | null = null;
  private chunks: Blob[] = [];
  private started = 0;
  private timer = 0;

  get recording() {
    return this.rec?.state === 'recording';
  }

  async start(onAutoStop: (c: Clip | null) => void) {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true } });
    const mime = pickMime();
    this.rec = new MediaRecorder(stream, mime ? { mimeType: mime, audioBitsPerSecond: 32_000 } : undefined);
    this.chunks = [];
    this.rec.ondataavailable = (e) => e.data.size && this.chunks.push(e.data);
    this.rec.start();
    this.started = performance.now();
    this.timer = window.setTimeout(() => this.stop().then(onAutoStop), MAX_SECS * 1000);
  }

  stop(): Promise<Clip | null> {
    clearTimeout(this.timer);
    const rec = this.rec;
    if (!rec || rec.state !== 'recording') return Promise.resolve(null);
    return new Promise((resolve) => {
      rec.onstop = async () => {
        rec.stream.getTracks().forEach((t) => t.stop());
        const secs = (performance.now() - this.started) / 1000;
        if (secs < 0.5) return resolve(null);
        const blob = new Blob(this.chunks, { type: rec.mimeType });
        const buf = new Uint8Array(await blob.arrayBuffer());
        let bin = '';
        for (let i = 0; i < buf.length; i += 0x8000) bin += String.fromCharCode(...buf.subarray(i, i + 0x8000));
        resolve({ audio: btoa(bin), mime: rec.mimeType || 'audio/webm', secs: Math.round(secs * 10) / 10 });
      };
      rec.stop();
    });
  }
}
