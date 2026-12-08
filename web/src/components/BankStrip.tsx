import { useEffect, useRef } from 'react';
import { act, memberName } from '../lib/socket';
import { useApp } from '../lib/store';
import type { RoomView } from '../lib/types';

let audio: AudioContext | null = null;

/** Two short tones and a buzz, so the admin can't miss a Bank request. */
function chime() {
  navigator.vibrate?.([80, 60, 80]);
  try {
    audio ??= new AudioContext();
    const t = audio.currentTime;
    [880, 1320].forEach((freq, i) => {
      const o = audio!.createOscillator();
      const g = audio!.createGain();
      const at = t + i * 0.16;
      o.frequency.value = freq;
      g.gain.setValueAtTime(0.0001, at);
      g.gain.exponentialRampToValueAtTime(0.2, at + 0.02);
      g.gain.exponentialRampToValueAtTime(0.0001, at + 0.25);
      o.connect(g).connect(audio!.destination);
      o.start(at);
      o.stop(at + 0.3);
    });
  } catch {
    // No audio (e.g. before any tap); the buzz and the strip still show it.
  }
}

/** Bank requests everyone can see; the admin answers them right here. */
export function BankStrip({ room, you, onOpenBank }: { room: RoomView; you: string; onOpenBank: () => void }) {
  const note = useApp((s) => s.bankNote);
  const admin = room.adminId === you;
  const asks = room.loans?.filter((l) => l.kind === 'bank') ?? [];
  const heard = useRef(new Set<string>());
  const askIds = asks.map((l) => l.id).join(',');

  useEffect(() => {
    let fresh = false;
    for (const l of asks) {
      if (!heard.current.has(l.id)) {
        heard.current.add(l.id);
        fresh ||= admin && l.from !== you;
      }
    }
    if (fresh) chime();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [askIds]);

  if (!asks.length && !note) return null;

  return (
    <div className="bank-strip" role="status" aria-live="polite">
      {asks.map((l) =>
        admin && l.from !== you ? (
          <div key={l.id} className="bank-pill bank-ask">
            <span className="grow"><b>{memberName(l.from)}</b> asks the Bank for <b>{l.amount}</b></span>
            <button className="btn btn-sm" onClick={() => act({ t: 'loanDecision', reqId: l.id, approve: false })}>Reject</button>
            <button className="btn btn-sm btn-dark" onClick={() => act({ t: 'loanDecision', reqId: l.id, approve: true })}>Approve</button>
          </div>
        ) : (
          <button key={l.id} className="bank-pill" onClick={onOpenBank}>
            <b>Bank</b> · {l.from === you ? 'You' : memberName(l.from)} asked for {l.amount} · waiting for {admin ? 'you' : memberName(room.adminId)}
          </button>
        ),
      )}
      {note && <div className="bank-pill bank-done"><b>Bank</b> · {note}</div>}
    </div>
  );
}
