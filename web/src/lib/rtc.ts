import { api } from './api';
import { onRtc, send } from './socket';

type Signal =
  | { kind: 'hello' }
  | { kind: 'bye' }
  | { kind: 'desc'; desc: RTCSessionDescriptionInit }
  | { kind: 'ice'; cand: RTCIceCandidateInit };

interface Peer {
  pc: RTCPeerConnection;
  audio: HTMLAudioElement;
  makingOffer: boolean;
  polite: boolean;
  restarted: boolean;
}

type Listener = (s: { on: boolean; muted: boolean; speaking: Set<string> }) => void;

/**
 * Live table voice: a small WebRTC mesh (≤7 people), signalled through the game socket.
 * Whoever joins says "hello"; everyone already on calls them, so offers rarely collide —
 * and when they do, perfect negotiation (polite/impolite by id) resolves it.
 */
class LiveVoice {
  private me = '';
  private stream: MediaStream | null = null;
  private peers = new Map<string, Peer>();
  private ice: RTCIceServer[] = [];
  private unsub: (() => void) | null = null;
  private poll = 0;
  private refresh = 0;
  private listeners = new Set<Listener>();
  on = false;
  muted = false;
  speaking = new Set<string>();

  subscribe(l: Listener) {
    this.listeners.add(l);
    return () => this.listeners.delete(l);
  }

  private emit() {
    this.listeners.forEach((l) => l({ on: this.on, muted: this.muted, speaking: this.speaking }));
  }

  private signal(to: string, data: Signal) {
    send({ t: 'rtc', to, data }).catch(() => {});
  }

  async start(me: string, others: string[]) {
    if (this.on) return;
    this.me = me;
    this.stream = await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
    });
    await this.loadIce();
    this.on = true;
    this.muted = false;
    this.unsub = onRtc((from, data) => this.onSignal(from, data as Signal));
    others.forEach((id) => this.signal(id, { kind: 'hello' }));
    this.poll = window.setInterval(() => this.levels(), 500);
    // Relay logins expire after a day; fetch fresh ones well before that.
    this.refresh = window.setInterval(() => this.loadIce(), 6 * 3600_000);
    addEventListener('online', this.onNetwork);
    this.emit();
  }

  private async loadIce() {
    this.ice = (await api.ice().catch(() => ({ iceServers: this.ice }))).iceServers;
    this.peers.forEach((p) => p.pc.setConfiguration({ iceServers: this.ice }));
  }

  /** Wi-Fi ↔ mobile data switch: find a new path at once instead of waiting for a timeout. */
  private onNetwork = () => this.peers.forEach((p) => p.pc.restartIce());

  stop() {
    if (!this.on) return;
    this.peers.forEach((_, id) => this.signal(id, { kind: 'bye' }));
    this.peers.forEach((p) => this.close(p));
    this.peers.clear();
    this.stream?.getTracks().forEach((t) => t.stop());
    this.stream = null;
    this.unsub?.();
    clearInterval(this.poll);
    clearInterval(this.refresh);
    removeEventListener('online', this.onNetwork);
    this.on = false;
    this.speaking = new Set();
    this.emit();
  }

  toggleMute() {
    this.muted = !this.muted;
    this.stream?.getAudioTracks().forEach((t) => (t.enabled = !this.muted));
    this.emit();
  }

  private drop(id: string) {
    const p = this.peers.get(id);
    if (p) this.close(p);
    this.peers.delete(id);
    if (this.speaking.delete(id)) this.emit();
  }

  private close(p: Peer) {
    p.pc.close();
    p.audio.srcObject = null;
    p.audio.remove();
  }

  private peer(id: string): Peer {
    const existing = this.peers.get(id);
    if (existing) return existing;

    const pc = new RTCPeerConnection({ iceServers: this.ice });
    const audio = document.createElement('audio');
    audio.autoplay = true;
    document.body.appendChild(audio);
    const p: Peer = { pc, audio, makingOffer: false, polite: this.me < id, restarted: false };
    this.peers.set(id, p);

    this.stream?.getTracks().forEach((t) => pc.addTrack(t, this.stream!));
    pc.ontrack = (e) => (audio.srcObject = e.streams[0] ?? new MediaStream([e.track]));
    pc.onicecandidate = (e) => e.candidate && this.signal(id, { kind: 'ice', cand: e.candidate.toJSON() });
    pc.onnegotiationneeded = async () => {
      try {
        p.makingOffer = true;
        await pc.setLocalDescription();
        this.signal(id, { kind: 'desc', desc: pc.localDescription!.toJSON() });
      } finally {
        p.makingOffer = false;
      }
    };
    pc.onconnectionstatechange = () => {
      if (pc.connectionState === 'connected') p.restarted = false;
      if (pc.connectionState === 'failed' && !p.restarted) {
        // First try a new network path on the same call.
        p.restarted = true;
        pc.restartIce();
      } else if (pc.connectionState === 'failed' || pc.connectionState === 'closed') {
        // Still broken: start over with a fresh connection.
        const retry = pc.connectionState === 'failed';
        this.drop(id);
        if (this.on && retry) this.signal(id, { kind: 'hello' });
      }
    };
    return p;
  }

  private async onSignal(from: string, s: Signal) {
    if (!this.on) return;
    try {
      switch (s.kind) {
        case 'hello': {
          const old = this.peers.get(from);
          if (old && old.pc.connectionState !== 'connected' && old.pc.connectionState !== 'connecting') this.drop(from);
          this.peer(from); // adding our tracks triggers the offer
          return;
        }
        case 'bye': {
          this.drop(from);
          return;
        }
        case 'desc': {
          const p = this.peer(from);
          const collision = s.desc.type === 'offer' && (p.makingOffer || p.pc.signalingState !== 'stable');
          if (collision && !p.polite) return;
          await p.pc.setRemoteDescription(s.desc);
          if (s.desc.type === 'offer') {
            await p.pc.setLocalDescription();
            this.signal(from, { kind: 'desc', desc: p.pc.localDescription!.toJSON() });
          }
          return;
        }
        case 'ice':
          await this.peers.get(from)?.pc.addIceCandidate(s.cand).catch(() => {});
          return;
      }
    } catch {
      /* a failed negotiation retries on the next hello */
    }
  }

  /** Reads remote audio levels from WebRTC stats — no audio graph per peer. */
  private async levels() {
    const now = new Set<string>();
    await Promise.all(
      [...this.peers].map(async ([id, p]) => {
        const stats = await p.pc.getStats().catch(() => null);
        stats?.forEach((r) => {
          if (r.type === 'inbound-rtp' && r.kind === 'audio' && (r.audioLevel ?? 0) > 0.05) now.add(id);
        });
      }),
    );
    const changed = now.size !== this.speaking.size || [...now].some((id) => !this.speaking.has(id));
    if (changed) {
      this.speaking = now;
      this.emit();
    }
  }
}

export const liveVoice = new LiveVoice();
