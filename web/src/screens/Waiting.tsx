import { useState } from 'react';
import { Avatar } from '../components/Avatar';
import { BankSheet } from '../components/BankSheet';
import { BankStrip } from '../components/BankStrip';
import { ChatDrawer } from '../components/ChatDrawer';
import { Prompts } from '../components/Prompts';
import { act, leaveGame } from '../lib/socket';
import { useApp } from '../lib/store';

/** Joined or sitting out while a round is on: wait here and get dealt in at the next boot. */
export function Waiting() {
  const room = useApp((s) => s.room)!;
  const you = useApp((s) => s.you);
  const unread = useApp((s) => s.unread);
  const [sheet, setSheet] = useState<'' | 'chat' | 'bank'>('');
  const rd = room.round!;
  const me = room.members.find((m) => m.id === you);
  const inRound = new Map(rd.players.map((p) => [p.id, p]));
  const turn = room.members.find((m) => m.id === rd.turn)?.name;

  return (
    <div className="light">
      <div className="page">
        <header>
          <div className="kicker">Waiting room · {room.code}</div>
          <h1 className="display" style={{ fontSize: 30, lineHeight: 1.1 }}>{room.title}</h1>
          <div className="muted" style={{ fontSize: 14 }}>at {room.home}</div>
        </header>

        <BankStrip room={room} you={you} onOpenBank={() => setSheet('bank')} />

        <section className="card-box panel waiting-now">
          <div className="row">
            <span className="live-dot" aria-hidden="true" />
            <h2 className="grow">Round {room.roundNo} is being played</h2>
          </div>
          <div className="muted" style={{ fontSize: 14 }}>
            Pot {rd.pot} · stake {rd.stake}{turn ? ` · ${turn}'s turn` : rd.phase === 'boot' ? ' · collecting boots' : ''}
          </div>
          <div style={{ fontWeight: 700 }}>
            {me?.sittingOut
              ? "You're sitting out. Sit back in to be dealt the next round."
              : `You'll be dealt in when the next round starts. Have ${room.config.boot} coins ready for the boot.`}
          </div>
          {me?.sittingOut && <button className="btn btn-dark" onClick={() => act({ t: 'sitOut', accept: false })}>Sit back in next round</button>}
        </section>

        <section className="panel-list">
          <h2>At the table ({room.members.length})</h2>
          <div className="card-box">
            {room.members.map((m, i) => {
              const p = inRound.get(m.id);
              const status = p ? (p.status === 'active' ? (p.seen ? 'Seen' : 'Blind') : p.status === 'packed' ? 'Packed' : 'Waiting for boot') : m.sittingOut ? 'Sitting out' : 'Next round';
              return (
                <div key={m.id} className="row" style={{ padding: '10px 12px', borderTop: i ? '1px solid #f0e8d8' : 'none', opacity: m.connected ? 1 : 0.55 }}>
                  <Avatar avatar={m.avatar} name={m.name} size={34} />
                  <span className="grow">
                    <b>{m.id === you ? 'You' : m.name}</b>{m.id === room.adminId && <span className="role-tag">Admin</span>}{m.bot && <span className="role-tag role-bot">Bot</span>}
                    <span className="muted" style={{ display: 'block', fontSize: 12 }}>{status}{m.id === rd.turn ? ' · playing now' : ''}</span>
                  </span>
                  <span style={{ fontWeight: 800 }}>{m.balance}</span>
                </div>
              );
            })}
          </div>
        </section>

        <div className="grid2">
          <button className="btn" onClick={() => setSheet('chat')}>Chat{unread ? ` (${unread})` : ''}</button>
          <button className="btn" onClick={() => setSheet('bank')}>Bank &amp; loans</button>
        </div>
        <button className="btn btn-danger-soft" onClick={() => void leaveGame()}>Leave game</button>
      </div>

      <Prompts room={room} you={you} />
      {sheet === 'chat' && <ChatDrawer onClose={() => setSheet('')} />}
      {sheet === 'bank' && <BankSheet room={room} you={you} onClose={() => setSheet('')} />}
    </div>
  );
}
