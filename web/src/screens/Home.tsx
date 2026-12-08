import { useEffect, useState, type FormEvent } from 'react';
import { Avatar } from '../components/Avatar';
import { Hero } from '../components/Hero';
import { api } from '../lib/api';
import { send } from '../lib/socket';
import { useApp } from '../lib/store';
import type { Profile } from '../lib/types';

const fmtNet = (n: number) => (n > 0 ? `+${n}` : String(n));
const day = (d: string) => new Date(d).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });

export function Home({ onProfile }: { onProfile: () => void }) {
  const user = useApp((s) => s.user)!;
  const connected = useApp((s) => s.connected);
  const [p, setP] = useState<Profile | null>(null);
  const first = user.name.split(' ')[0];
  const [title, setTitle] = useState('');
  const [code, setCode] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    api.profile().then(setP).catch(() => {});
  }, []);

  const go = (msg: Parameters<typeof send>[0]) => {
    setError('');
    send(msg).catch((err: Error) => setError(err.message));
  };
  const submit = (msg: Parameters<typeof send>[0]) => (e: FormEvent) => {
    e.preventDefault();
    go(msg);
  };

  const s = p?.stats;
  const recent = p?.games.slice(0, 4) ?? [];

  return (
    <div className="start">
      <Hero compact>
        <button className="home-me" onClick={onProfile} aria-label="Open your profile">
          <Avatar avatar={user.avatar} name={user.name} size={52} ring="rgba(255,211,110,.7)" />
          <span className="grow">
            <span className="home-hi">Hi, {first}</span>
            <span className="home-sub">View profile</span>
          </span>
          <span className="home-chev" aria-hidden="true">›</span>
        </button>
        <div className="home-stats">
          {[
            ['Games', s ? String(s.games) : '–'],
            ['Rounds won', s ? String(s.roundsWon) : '–'],
            ['Net coins', s ? fmtNet(s.totalNet) : '–'],
          ].map(([k, v]) => (
            <div key={k}>
              <b>{v}</b>
              <small>{k}</small>
            </div>
          ))}
        </div>
      </Hero>

      <div className="start-card home-body">
        <section className="home-card">
          <h2>Join a game</h2>
          <form className="home-join" onSubmit={submit({ t: 'join', code })}>
            <input className="input code-input" value={code} aria-label="Room code"
              onChange={(e) => setCode(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, '').slice(0, 6))}
              placeholder="ROOM CODE" autoCapitalize="characters" autoComplete="off" spellCheck={false} />
            <button className="btn btn-dark" disabled={!connected || code.length < 6}>Join</button>
          </form>
        </section>

        <section className="home-card">
          <h2>Host a game</h2>
          <form className="home-join" onSubmit={submit({ t: 'create', title: title.trim() || `${first}'s game` })}>
            <input className="input" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={40} placeholder={`${first}'s game`} aria-label="Game name" />
            <button className="btn btn-gold" disabled={!connected}>Host</button>
          </form>
        </section>

        {error && <div className="error" role="alert">{error}</div>}

        {recent.length > 0 && (
          <section className="lobby-sec">
            <h2 className="lobby-h">Recent games</h2>
            <div className="menu-group">
              {recent.map((n) => (
                <button key={n.room} className="menu-row" disabled={!connected} onClick={() => go({ t: 'join', code: n.room })}>
                  <span className={`game-dot${n.live ? ' live' : ''}`} aria-hidden="true" />
                  <span className="menu-txt">
                    <b className="ellipsis">{n.title}</b>
                    <small>{n.live ? 'Live now' : day(n.date)} · {n.home}</small>
                  </span>
                  {n.live ? <span className="pill-live">Rejoin</span> : <span className="game-net" style={{ color: n.net >= 0 ? '#1e6b3f' : '#b42318' }}>{fmtNet(n.net)}</span>}
                  <span className="menu-chev">›</span>
                </button>
              ))}
            </div>
          </section>
        )}
      </div>
    </div>
  );
}
