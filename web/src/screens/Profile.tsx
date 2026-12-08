import { useEffect, useState } from 'react';
import { Avatar, AVATAR_COLORS, CHARACTER_IDS } from '../components/Avatar';
import { Hero } from '../components/Hero';
import { api } from '../lib/api';
import { setState, toast, useApp } from '../lib/store';
import { HAND_NAMES, type Avatar as AvatarT, type Profile as ProfileT } from '../lib/types';

/** Crops to a centred square, scales to 256px and encodes WebP so uploads stay ~20 KB. */
async function squareWebp(file: File): Promise<string> {
  const bmp = await createImageBitmap(file);
  const side = Math.min(bmp.width, bmp.height);
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = 256;
  canvas.getContext('2d')!.drawImage(bmp, (bmp.width - side) / 2, (bmp.height - side) / 2, side, side, 0, 0, 256, 256);
  const blob = await new Promise<Blob>((res, rej) => canvas.toBlob((b) => (b ? res(b) : rej(new Error('encode failed'))), 'image/webp', 0.85));
  const buf = new Uint8Array(await blob.arrayBuffer());
  let bin = '';
  for (let i = 0; i < buf.length; i++) bin += String.fromCharCode(buf[i]!);
  return btoa(bin);
}

const fmtNet = (n: number) => (n > 0 ? `+${n}` : String(n));
const day = (d: string) => new Date(d).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' });

export function Profile({ onBack, onSignOut }: { onBack: () => void; onSignOut: () => void }) {
  const user = useApp((s) => s.user)!;
  const [p, setP] = useState<ProfileT | null>(null);
  const [editing, setEditing] = useState(false);
  const [more, setMore] = useState<'idle' | 'loading' | 'done'>('idle');

  useEffect(() => {
    api.profile().then(setP).catch((e: Error) => toast(e.message));
  }, []);

  // Older games load on demand, 10 at a time.
  const loadMore = () => {
    if (!p) return;
    setMore('loading');
    api.games(p.games.length)
      .then((rows) => {
        setP((cur) => (cur ? { ...cur, games: [...cur.games, ...rows] } : cur));
        setMore(rows.length < 10 ? 'done' : 'idle');
      })
      .catch((e: Error) => { toast(e.message); setMore('idle'); });
  };

  const s = p?.stats;
  const stats: [string, string | number][] = [
    ['Games', s?.games ?? '–'],
    ['Rounds won', s ? s.roundsWon : '–'],
    ['Win rate', s && s.roundsPlayed ? `${Math.round((100 * s.roundsWon) / s.roundsPlayed)}%` : '–'],
    ['Net coins', s ? fmtNet(s.totalNet) : '–'],
    ['Biggest pot', s?.biggestWin || '–'],
    ['Best hand', s?.bestHand ? HAND_NAMES[s.bestHand] : '–'],
  ];

  return (
    <div className="start">
      <Hero compact>
        <div className="prof-top">
          <button className="icon-btn" onClick={onBack} aria-label="Back to home">‹</button>
          <span className="prof-top-title">Profile</span>
          <button className="btn btn-sm hero-btn-ghost" onClick={onSignOut}>Sign out</button>
        </div>
        <button className="prof-avatar" onClick={() => setEditing(true)} aria-label="Edit profile">
          <Avatar avatar={user.avatar} name={user.name} size={92} ring="rgba(255,211,110,.8)" />
          <span className="prof-edit" aria-hidden="true">✎</span>
        </button>
        <h1 className="prof-name">{user.name}</h1>
        <div className="prof-email">{user.email}</div>
        <button className="btn btn-sm hero-btn" onClick={() => setEditing(true)}>Edit profile</button>
      </Hero>

      <div className="start-card prof-body">
        <section className="lobby-sec">
          <h2 className="lobby-h">Stats</h2>
          <div className="stat-grid">
            {stats.map(([k, v]) => (
              <div key={k}>
                <b style={k === 'Net coins' && s ? { color: s.totalNet >= 0 ? '#1e6b3f' : '#b42318' } : undefined}>{v}</b>
                <small>{k}</small>
              </div>
            ))}
          </div>
        </section>

        <section className="lobby-sec">
          <h2 className="lobby-h">Leaderboard</h2>
          {p?.leaderboard.length === 0 ? (
            <div className="empty">Play a game with friends to see who's on top.</div>
          ) : (
            <div className="menu-group">
              {p?.leaderboard.map((l, i) => (
                <div key={l.userId} className={`menu-row${l.userId === user.id ? ' me' : ''}`} style={{ cursor: 'default' }}>
                  <span className={`rank rank-${i + 1}`}>{i + 1}</span>
                  <Avatar avatar={l.avatar} name={l.name} size={34} />
                  <span className="menu-txt">
                    <b>{l.userId === user.id ? `${l.name} (You)` : l.name}</b>
                    <small>{l.games} {l.games === 1 ? 'game' : 'games'} · {l.roundsWon} {l.roundsWon === 1 ? 'round' : 'rounds'} won</small>
                  </span>
                  <span className="game-net" style={{ color: l.totalNet >= 0 ? '#1e6b3f' : '#b42318' }}>{fmtNet(l.totalNet)}</span>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="lobby-sec">
          <h2 className="lobby-h">Your games {s && s.games > 0 && <span>{s.games}</span>}</h2>
          {p?.games.length === 0 ? (
            <div className="empty">No games yet. Host one from Home.</div>
          ) : (
            <div className="menu-group">
              {p?.games.map((n) => (
                <div key={n.room} className="menu-row" style={{ cursor: 'default' }}>
                  <span className={`game-dot${n.live ? ' live' : ''}`} aria-hidden="true" />
                  <span className="menu-txt">
                    <b className="ellipsis">{n.title}</b>
                    <small>{day(n.date)} · {n.home} · won {n.roundsWon} of {n.roundsPlayed}</small>
                    <small className="ellipsis">{n.players.join(', ')}</small>
                  </span>
                  <span className="game-net" style={{ color: n.net >= 0 ? '#1e6b3f' : '#b42318' }}>{fmtNet(n.net)}</span>
                </div>
              ))}
              {p && more !== 'done' && p.games.length < (s?.games ?? 0) && (
                <button className="menu-row menu-more" onClick={loadMore} disabled={more === 'loading'}>
                  {more === 'loading' ? 'Loading…' : `Show ${Math.min(10, (s?.games ?? 0) - p.games.length)} more`}
                </button>
              )}
            </div>
          )}
        </section>
      </div>

      {editing && <EditProfile onClose={() => setEditing(false)} />}
    </div>
  );
}

function EditProfile({ onClose }: { onClose: () => void }) {
  const user = useApp((s) => s.user)!;
  const [name, setName] = useState(user.name);
  const [avatar, setAvatar] = useState<AvatarT>(user.avatar);
  const [busy, setBusy] = useState(false);
  const character = avatar.kind === 'character' ? avatar.character : '';
  const color = avatar.color ?? AVATAR_COLORS[0]!;
  const changed = name.trim() !== user.name || JSON.stringify(avatar) !== JSON.stringify(user.avatar);

  const save = async () => {
    if (!name.trim()) return toast('Enter your name');
    setBusy(true);
    try {
      setState({ user: await api.updateMe(name.trim(), avatar) });
      toast('Profile saved');
      onClose();
    } catch (e) {
      toast((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const upload = async (file?: File) => {
    if (!file) return;
    setBusy(true);
    try {
      const u = await api.uploadAvatar(await squareWebp(file), 'image/webp');
      setState({ user: u });
      setAvatar(u.avatar);
    } catch (e) {
      toast((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="scrim scrim-top" onClick={onClose}>
      <div className="sheet edit-sheet" onClick={(e) => e.stopPropagation()} role="dialog" aria-label="Edit profile">
        <div className="menu-head">
          <h2 className="display">Edit profile</h2>
          <button className="menu-close" aria-label="Close" onClick={onClose}>×</button>
        </div>

        <div className="edit-preview">
          <Avatar avatar={avatar} name={name} size={84} />
        </div>

        <label className="field">
          <span>Name <span className="req" aria-hidden="true">*</span></span>
          <input className="input" value={name} onChange={(e) => setName(e.target.value)} maxLength={24} autoComplete="given-name" />
        </label>

        <div className="field">
          <span>Avatar</span>
          <div className="avatar-grid">
            {CHARACTER_IDS.map((id) => (
              <button key={id} className="avatar-pick" aria-label={`Avatar ${Number(id.slice(1))}`} aria-pressed={character === id}
                onClick={() => setAvatar({ kind: 'character', character: id, color })}>
                <Avatar avatar={{ kind: 'character', character: id, color }} name="" size={56} />
              </button>
            ))}
          </div>
        </div>

        <div className="field">
          <span>Background</span>
          <div className="color-row" role="group" aria-label="Background colour">
            {AVATAR_COLORS.map((c) => (
              <button key={c} className="color-dot" aria-label={`Colour ${c}`} aria-pressed={color === c && !!character} style={{ background: c }}
                onClick={() => setAvatar({ kind: 'character', character: character || 'c01', color: c })} />
            ))}
          </div>
        </div>

        <div className="edit-photo">
          <label className="btn btn-sm">
            Upload photo
            <input type="file" accept="image/*" className="sr-only" onChange={(e) => upload(e.target.files?.[0])} />
          </label>
          {user.googlePicture && (
            <button className="btn btn-sm" onClick={() => setAvatar({ kind: 'google', url: user.googlePicture })}>Use Google photo</button>
          )}
        </div>

        <button className="btn btn-dark" onClick={save} disabled={busy || !changed}>{busy ? 'Saving…' : 'Save'}</button>
      </div>
    </div>
  );
}
