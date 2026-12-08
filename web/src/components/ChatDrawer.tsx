import { useEffect, useRef, useState } from 'react';
import { Avatar } from './Avatar';
import { mediaUrl } from '../lib/api';
import { Recorder } from '../lib/recorder';
import { act, send } from '../lib/socket';
import { setState, toast, useApp } from '../lib/store';

const QUICK = ['Pack kar de!', 'Blind chal', 'Show maang', 'Nice hand', 'Chai break?'];
const recorder = new Recorder();

export function ChatDrawer({ onClose }: { onClose: () => void }) {
  const chat = useApp((s) => s.chat);
  const room = useApp((s) => s.room)!;
  const you = useApp((s) => s.you);
  const [text, setText] = useState('');
  const [rec, setRec] = useState(false);
  const end = useRef<HTMLDivElement>(null);

  useEffect(() => {
    setState({ chatOpen: true, unread: 0 });
    return () => setState({ chatOpen: false });
  }, []);
  useEffect(() => end.current?.scrollIntoView({ block: 'end' }), [chat.length]);

  const member = (id?: string) => room.members.find((m) => m.id === id);
  const say = (t: string) => t.trim() && act({ t: 'chat', text: t.trim() });

  const sendClip = (clip: Awaited<ReturnType<Recorder['stop']>>) => {
    setRec(false);
    if (clip) send({ t: 'voice', ...clip }).catch((e: Error) => toast(e.message));
  };
  const startRec = async () => {
    try {
      await recorder.start(sendClip);
      setRec(true);
    } catch {
      toast('Allow the microphone to send voice notes');
    }
  };

  return (
    <div className="scrim scrim-top" onClick={onClose}>
      <div className="sheet sheet-dark" style={{ height: '82dvh', padding: 0, gap: 0 }} onClick={(e) => e.stopPropagation()} role="dialog" aria-label="Chat">
        <div className="row" style={{ padding: '14px 14px 8px' }}>
          <h2 className="display grow" style={{ fontSize: 22, color: '#ffd36e' }}>Chat · {room.home}</h2>
          <button className="icon-btn" onClick={onClose} aria-label="Close chat">✕</button>
        </div>

        <div style={{ flex: 1, overflow: 'auto', padding: '6px 14px', display: 'flex', flexDirection: 'column', gap: 8 }}>
          {chat.map((m) => {
            if (m.kind === 'system') return <div key={m.id} className="sys">{m.text}</div>;
            const mine = m.from === you;
            const who = member(m.from);
            return (
              <div key={m.id} className="row" style={{ alignSelf: mine ? 'flex-end' : 'flex-start', alignItems: 'flex-end', gap: 6, maxWidth: '85%' }}>
                {!mine && <Avatar avatar={who?.avatar} name={who?.name ?? ''} size={26} />}
                <div style={{ display: 'flex', flexDirection: 'column', gap: 2, alignItems: mine ? 'flex-end' : 'flex-start' }}>
                  {!mine && <span style={{ fontSize: 11, fontWeight: 700, color: who?.color }}>{who?.name}</span>}
                  {m.kind === 'voice' && m.url ? (
                    <audio controls preload="none" src={mediaUrl(m.url)} style={{ height: 36, maxWidth: 230 }} aria-label={`Voice note, ${m.secs} seconds`} />
                  ) : m.kind === 'voice' ? (
                    <div className="bubble muted">Voice note unavailable</div>
                  ) : (
                    <div className="bubble" style={{ background: mine ? '#ffd36e' : 'rgba(255,255,255,.1)', color: mine ? '#1a1208' : '#fff' }}>{m.text}</div>
                  )}
                </div>
              </div>
            );
          })}
          <div ref={end} />
        </div>

        <div className="row" style={{ padding: '6px 14px', overflowX: 'auto', gap: 6 }}>
          {QUICK.map((q) => <button key={q} className="btn btn-ghost btn-sm" style={{ flex: 'none' }} onClick={() => say(q)}>{q}</button>)}
        </div>

        <form className="row" style={{ padding: '6px 14px calc(14px + env(safe-area-inset-bottom))' }} onSubmit={(e) => { e.preventDefault(); say(text); setText(''); }}>
          <label className="grow">
            <span className="sr-only">Message</span>
            <input className="chat-input" value={text} onChange={(e) => setText(e.target.value)} placeholder="Message the table" maxLength={500}
              style={{ width: '100%', height: 48, borderRadius: 24, border: '1px solid rgba(255,255,255,.25)', background: 'rgba(255,255,255,.08)', padding: '0 16px', fontSize: 16 }} />
          </label>
          <button type="button" className={`icon-btn${rec ? ' rec' : ''}`} aria-label={rec ? 'Release to send voice note' : 'Hold to record a voice note'}
            style={{ width: 48, height: 48, borderRadius: 24, background: rec ? '#e5484d' : '#ffd36e', color: '#1a1208', border: 'none', touchAction: 'none' }}
            onPointerDown={startRec} onPointerUp={() => recorder.stop().then(sendClip)} onPointerLeave={() => rec && recorder.stop().then(sendClip)}>
            <svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true"><rect x="9" y="3" width="6" height="11" rx="3" /><path d="M5 11a7 7 0 0 0 14 0M12 18v3" /></svg>
          </button>
        </form>
      </div>
    </div>
  );
}
