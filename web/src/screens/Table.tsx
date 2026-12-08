import { useEffect, useMemo, useState, useSyncExternalStore } from 'react';
import { BankSheet } from '../components/BankSheet';
import { Avatar } from '../components/Avatar';
import { BankStrip } from '../components/BankStrip';
import { ChatDrawer } from '../components/ChatDrawer';
import { PlayingCard } from '../components/PlayingCard';
import { Prompts } from '../components/Prompts';
import { Seat } from '../components/Seat';
import { liveVoice } from '../lib/rtc';
import { act, leaveGame } from '../lib/socket';
import { toast, useApp } from '../lib/store';
import { theme } from '../lib/themes';
import { shareInvite } from '../lib/invite';
import type { RoomView, Variant } from '../lib/types';

const VARIANT_NAME: Record<Variant, string> = { classic: 'Classic', ak47: 'AK47', muflis: 'Muflis' };
const REASON: Record<string, string> = { 'last-standing': 'everyone else packed', show: 'show', 'pot-limit': 'pot limit hit — everyone showed', 'not-enough-players': 'not enough players paid the boot' };

const voiceSnap = () => liveVoice;
let voiceVer = 0;
const voiceSub = (l: () => void) => liveVoice.subscribe(() => { voiceVer++; l(); });
function useVoice() {
  useSyncExternalStore(voiceSub, () => voiceVer);
  return voiceSnap();
}

/** The player one seat after the current dealer picks the next game when the admin allows it. */
function nextDealer(room: RoomView) {
  const ms = room.members;
  const at = ms.findIndex((m) => m.id === room.dealerId);
  for (let k = 1; k <= ms.length; k++) {
    const m = ms[(at + k) % ms.length]!;
    if (m.connected && !m.sittingOut) return m.id;
  }
  return '';
}

export function Table() {
  const room = useApp((s) => s.room)!;
  const you = useApp((s) => s.you);
  const unread = useApp((s) => s.unread);
  const voice = useVoice();
  const [sheet, setSheet] = useState<'' | 'chat' | 'bank' | 'menu'>('');
  const [confirmEnd, setConfirmEnd] = useState(false);
  const t = theme(room.theme);
  const rd = room.round;
  const legal = rd?.legal;
  const me = room.members.find((m) => m.id === you);
  const myPlayer = rd?.players.find((p) => p.id === you);
  const pendingLoans = room.loans?.length ?? 0;

  // Buzz once when it becomes your turn.
  useEffect(() => {
    if (legal?.myTurn) navigator.vibrate?.(60);
  }, [legal?.myTurn, rd?.turn]);

  // Seats: you at the bottom, everyone else clockwise around the oval.
  const seats = useMemo(() => {
    const ids = room.members.filter((m) => !m.left || m.id === you).map((m) => m.id);
    const start = Math.max(0, ids.indexOf(you));
    const ordered = [...ids.slice(start), ...ids.slice(0, start)];
    return ordered.map((id, i) => {
      const a = Math.PI / 2 + (i * 2 * Math.PI) / ordered.length;
      return { id, x: 50 + 41 * Math.cos(a), y: 49 + 41 * Math.sin(a) };
    });
  }, [room.members, you]);

  const toggleVoice = async () => {
    if (voice.on) return liveVoice.stop();
    try {
      await liveVoice.start(you, room.members.filter((m) => m.id !== you && m.connected).map((m) => m.id));
    } catch {
      toast('Allow the microphone to talk at the table');
    }
  };

  const ended = rd?.phase === 'ended' ? rd.result : null;
  const canPickVariant = room.config.variantMode === 'dealer' && nextDealer(room) === you;
  const potPct = rd ? Math.min(100, Math.round((100 * rd.pot) / rd.potLimit)) : 0;

  return (
    <div className="table-screen" style={{ background: t.scene, ['--accent' as string]: t.accent }}>
      <header className="topbar">
        <button className="icon-btn" aria-label="Menu" onClick={() => setSheet('menu')}>
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16" /></svg>
          {room.adminId === you && pendingLoans > 0 && <span className="badge">{pendingLoans}</span>}
        </button>
        <div className="grow">
          <div className="display" style={{ fontSize: 21, lineHeight: 1.1, color: t.accent, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>{room.home}</div>
          <div className="muted" style={{ fontSize: 11 }}>{room.code} · Round {room.roundNo} · {VARIANT_NAME[rd?.variant ?? room.nextVariant] ?? 'Classic'}{room.endAfterRound ? ' · last round' : room.status === 'paused' ? ' · paused' : ''}</div>
        </div>
        {voice.on && (
          <button className="icon-btn" aria-label={voice.muted ? 'Unmute' : 'Mute'} onClick={() => liveVoice.toggleMute()} style={{ background: voice.muted ? '#e5484d' : undefined }}>
            {voice.muted ? '🔇' : '🎙'}
          </button>
        )}
        <button className="icon-btn" aria-label={voice.on ? 'Leave live voice' : 'Join live voice'} aria-pressed={voice.on} onClick={toggleVoice}
          style={{ background: voice.on ? '#2fbf71' : undefined, borderColor: voice.on ? '#2fbf71' : undefined }}>
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true"><path d="M3 14v-2a9 9 0 0 1 18 0v2" /><rect x="3" y="14" width="4" height="6" rx="1" /><rect x="17" y="14" width="4" height="6" rx="1" /></svg>
        </button>
        <button className="icon-btn" aria-label={`Chat${unread ? `, ${unread} unread` : ''}`} onClick={() => setSheet('chat')}>
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true"><path d="M4 5h16v11H8l-4 4z" /></svg>
          {unread > 0 && <span className="badge">{unread}</span>}
        </button>
      </header>

      <BankStrip room={room} you={you} onOpenBank={() => setSheet('bank')} />

      <div className="felt-area">
        <div className="rail" style={{ background: t.rail }} />
        <div className="felt" style={{ background: t.felt }}>
          {ended ? (
            <>
              <div style={{ fontSize: 11, letterSpacing: '.12em', textTransform: 'uppercase' }}>Round {room.roundNo}</div>
              <div className="display" style={{ fontSize: 24, color: t.accent, lineHeight: 1.1, padding: '0 16px' }}>
                {ended.winners.length ? `${ended.winners.map((w) => (w === you ? 'You' : room.members.find((m) => m.id === w)?.name)).join(' & ')} won` : 'Boots returned'}
              </div>
              <div style={{ fontSize: 12, padding: '0 20px' }}>{REASON[ended.reason]}</div>
              {room.status === 'playing' && <div className="muted" style={{ fontSize: 11 }}>Next round in a few seconds…</div>}
            </>
          ) : (
            <>
              <div style={{ fontSize: 11, letterSpacing: '.12em', textTransform: 'uppercase', opacity: 0.8 }}>Pot</div>
              <div className="display" style={{ fontSize: 40, lineHeight: 1, color: t.accent }}>{rd?.pot ?? 0}</div>
              <div className="pot-bar"><div style={{ width: `${potPct}%`, background: t.accent }} /></div>
              <div style={{ fontSize: 11 }}>Pot limit {rd?.potLimit ?? room.config.potLimit} · then everyone shows</div>
              <div style={{ fontSize: 12, padding: '3px 10px', borderRadius: 999, background: 'rgba(0,0,0,.28)', marginTop: 4 }}>Stake {rd?.stake ?? room.config.boot} · Boot {room.config.boot}</div>
            </>
          )}
        </div>

        {seats.map((s) => {
          const m = room.members.find((x) => x.id === s.id)!;
          return (
            <Seat key={s.id} member={m} player={rd?.players.find((p) => p.id === s.id)} x={s.x} y={s.y} isYou={s.id === you}
              isDealer={room.dealerId === s.id} isTurn={rd?.turn === s.id} deadline={rd?.turn === s.id || rd?.phase === 'boot' ? room.deadline : 0}
              accent={t.accent} speaking={voice.speaking.has(s.id)} won={ended?.payouts[s.id]} hand={ended?.hands[s.id]} />
          );
        })}
      </div>

      <section className="hand" aria-label="Your hand">
        <div className="row" style={{ alignItems: 'flex-end', justifyContent: 'space-between' }}>
          <div className="row" style={{ gap: 6 }}>
            {myPlayer?.dealt
              ? (myPlayer.cards ?? [null, null, null]).map((c, i) => <PlayingCard key={`${room.roundNo}-${i}`} card={c} size="lg" delay={i * 90} />)
              : <span className="muted" style={{ fontSize: 13 }}>{rd?.phase === 'boot' ? 'Waiting for boots…' : 'You join next round'}</span>}
          </div>
          <div style={{ textAlign: 'right' }}>
            <div className="muted" style={{ fontSize: 11 }}>{me?.name} · {myPlayer?.status === 'active' ? (myPlayer.seen ? 'seen' : 'blind') : myPlayer?.status ?? 'watching'}</div>
            <div className="display" style={{ fontSize: 26, lineHeight: 1.1, color: t.accent }}>{me?.balance ?? 0} coins</div>
            <button onClick={() => setSheet('bank')} style={{ background: 'none', border: 'none', padding: 0, color: 'rgba(255,255,255,.8)', fontSize: 11, textDecoration: 'underline' }}>
              Loan {me?.bankLoan ?? 0} / {room.config.loanLimit} · Bank
            </button>
          </div>
        </div>

        <div style={{ fontSize: 12, minHeight: 16 }} className="muted">
          {legal?.myTurn
            ? myPlayer?.seen ? 'Your turn · seen: chaal is 2× or 4× the stake' : 'Your turn · blind: chaal is 1× or 2× the stake — stay blind as long as you like'
            : rd?.turn ? `Waiting for ${room.members.find((m) => m.id === rd.turn)?.name}…` : ''}
        </div>

        {canPickVariant && rd?.phase !== 'betting' && (
          <div className="row" role="group" aria-label="Pick the next game">
            <span className="muted" style={{ fontSize: 12 }}>You deal next — pick:</span>
            {(['classic', 'ak47', 'muflis'] as Variant[]).map((v) => (
              <button key={v} className="btn btn-ghost btn-sm" aria-pressed={room.nextVariant === v} onClick={() => act({ t: 'chooseVariant', variant: v })}
                style={{ background: room.nextVariant === v ? t.accent : undefined, color: room.nextVariant === v ? '#1a1208' : undefined }}>{VARIANT_NAME[v]}</button>
            ))}
          </div>
        )}

        <div className="grid4">
          <button className="btn btn-ghost" disabled={!legal?.canPack} onClick={() => act({ t: 'act', act: 'pack' })}>Pack</button>
          <button className="btn btn-ghost" disabled={!legal?.canSee} onClick={() => act({ t: 'act', act: 'see' })}>See</button>
          <button className="btn btn-ghost" disabled={!legal?.sideShow} onClick={() => act({ t: 'act', act: 'sideshow' })}>Side show</button>
          <button className="btn btn-ghost" disabled={!legal?.show} onClick={() => act({ t: 'act', act: 'show' })}>Show{legal?.show ? ` ${legal.show}` : ''}</button>
        </div>
        <div className="grid2">
          <button className="btn btn-gold" style={{ minHeight: 54, fontSize: 16 }} disabled={!legal?.myTurn} onClick={() => act({ t: 'act', act: 'chaal' })}>
            Chaal {legal?.chaal || ''}
          </button>
          <button className="btn" style={{ minHeight: 54, fontSize: 16, color: t.accent }} disabled={!legal?.myTurn || legal.raise === legal.chaal}
            onClick={() => act({ t: 'act', act: 'chaal', raise: true })}>
            Raise {legal?.raise || ''}
          </button>
        </div>
      </section>

      <Prompts room={room} you={you} />

      {sheet === 'chat' && <ChatDrawer onClose={() => setSheet('')} />}
      {sheet === 'bank' && <BankSheet room={room} you={you} onClose={() => setSheet('')} />}
      {sheet === 'menu' && (
        <div className="scrim scrim-top" onClick={() => { setSheet(''); setConfirmEnd(false); }}>
          <div className="sheet menu-sheet" onClick={(e) => e.stopPropagation()} role="dialog" aria-label="Menu">
            <div className="menu-head">
              <div>
                <h2 className="display">{room.title}</h2>
                <div className="muted">{room.code} · Round {room.roundNo} · {VARIANT_NAME[rd?.variant ?? room.nextVariant] ?? 'Classic'}</div>
              </div>
              <button className="menu-close" aria-label="Close menu" onClick={() => setSheet('')}>×</button>
            </div>

            <div className="menu-group">
              <button className="menu-row" onClick={() => shareInvite(room)}>
                <span className="menu-ic">+</span>
                <span className="menu-txt"><b>Invite friends</b><small>They join from the next round</small></span>
                <span className="menu-chev">›</span>
              </button>
              <button className="menu-row" onClick={() => setSheet('bank')}>
                <span className="menu-ic">₹</span>
                <span className="menu-txt"><b>Bank &amp; settlement</b><small>Loans, balances, who pays whom</small></span>
                {pendingLoans > 0 && <span className="menu-badge">{pendingLoans}</span>}
                <span className="menu-chev">›</span>
              </button>
              <button className="menu-row" onClick={() => act({ t: 'sitOut', accept: !me?.sittingOut })}>
                <span className="menu-ic">{me?.sittingOut ? '▶' : '⏸'}</span>
                <span className="menu-txt"><b>{me?.sittingOut ? 'Sit back in' : 'Sit out'}</b><small>{me?.sittingOut ? 'You’ll be dealt in next round' : 'Skip rounds from the next one'}</small></span>
              </button>
              {room.adminId === you && (
                <button className="menu-row" onClick={() => act({ t: room.status === 'playing' ? 'pause' : 'start' })}>
                  <span className="menu-ic">{room.status === 'playing' ? '⏯' : '▶'}</span>
                  <span className="menu-txt"><b>{room.status === 'playing' ? 'Pause the game' : 'Resume the game'}</b><small>{room.status === 'playing' ? 'Stops after this round' : 'Deals the next round'}</small></span>
                </button>
              )}
            </div>

            {room.adminId === you && (
              <>
                <div className="menu-label">Bots</div>
                <div className="menu-group">
                  {room.members.filter((m) => m.bot).map((b) => (
                    <div key={b.id} className="menu-row menu-bot">
                      <Avatar avatar={b.avatar} name={b.name} size={34} />
                      <span className="menu-txt"><b>{b.name}</b><small>{b.balance} coins · {b.sittingOut ? 'sitting out' : 'playing'}</small></span>
                      <button className={`menu-toggle${b.sittingOut ? '' : ' on'}`} role="switch" aria-checked={!b.sittingOut}
                        aria-label={`${b.name} plays`} onClick={() => act({ t: 'removeBot', to: b.id })}><span /></button>
                    </div>
                  ))}
                  {room.members.length < 7 && (
                    <button className="menu-row" onClick={() => act({ t: 'addBot' })}>
                      <span className="menu-ic">+</span>
                      <span className="menu-txt"><b>Add bot</b><small>Joins from the next round</small></span>
                    </button>
                  )}
                </div>
              </>
            )}

            {room.adminId === you ? (
              confirmEnd ? (
                <div className="menu-confirm" role="alertdialog" aria-label="End the game">
                  <b>End the game for everyone?</b>
                  <small>{rd && rd.phase !== 'ended' ? 'This round is finished first. ' : ''}Everyone sees the final results and who pays whom.</small>
                  <div className="grid2">
                    <button className="btn" onClick={() => setConfirmEnd(false)}>Cancel</button>
                    <button className="btn btn-danger" onClick={() => { act({ t: 'end' }); setConfirmEnd(false); setSheet(''); }}>End game</button>
                  </div>
                </div>
              ) : room.endAfterRound ? (
                <div className="menu-confirm"><b>The game ends after this round</b></div>
              ) : (
                <button className="menu-leave" onClick={() => setConfirmEnd(true)}>
                  End game <small>For everyone, with final results</small>
                </button>
              )
            ) : (
              <button className="menu-leave" onClick={() => { liveVoice.stop(); void leaveGame(); }}>
                Leave game <small>You're packed; your coins stay in the settle-up</small>
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
