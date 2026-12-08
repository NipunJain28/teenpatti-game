import { useEffect, useState } from 'react';
import { Avatar } from '../components/Avatar';
import { Hero } from '../components/Hero';
import { act, leaveGame, memberName, send } from '../lib/socket';
import { toast, useApp } from '../lib/store';
import { THEME_NAMES, theme } from '../lib/themes';
import { shareInvite } from '../lib/invite';
import type { Config } from '../lib/types';

const VARIANTS: [Config['variantMode'], string][] = [['classic', 'Classic'], ['ak47', 'AK47'], ['muflis', 'Muflis'], ['dealer', "Dealer's choice"]];
const COINS = [1, 5, 10, 20, 50, 100];

const RULES: { key: 'boot' | 'potLimit' | 'loanLimit' | 'turnSeconds'; label: string; unit?: string; min: number }[] = [
  { key: 'boot', label: 'Boot', unit: 'coins', min: 1 },
  { key: 'potLimit', label: 'Pot limit', unit: 'coins', min: 2 },
  { key: 'loanLimit', label: 'Bank loan limit', unit: 'coins', min: 0 },
  { key: 'turnSeconds', label: 'Turn timer', unit: 'sec', min: 0 },
];

export function Lobby() {
  const room = useApp((s) => s.room)!;
  const you = useApp((s) => s.you);
  const admin = room.adminId === you;
  const [cfg, setCfg] = useState<Config>(room.config);
  const [ending, setEnding] = useState(false);

  useEffect(() => setCfg(room.config), [room.config]);

  const dirty = JSON.stringify(cfg) !== JSON.stringify(room.config);

  // Settings save themselves shortly after the Admin stops changing them.
  useEffect(() => {
    if (!admin || !dirty) return;
    const t = window.setTimeout(() => {
      send({ t: 'config', config: cfg }).catch((e: Error) => {
        toast(e.message);
        setCfg(room.config); // refused: show what is really saved
      });
    }, 500);
    return () => clearTimeout(t);
  }, [admin, dirty, cfg, room.config]);

  const set = (patch: Partial<Config>) => setCfg((c) => ({ ...c, ...patch }));
  const count = (v: number) => cfg.denoms.find((d) => d.value === v)?.count ?? 0;
  const setCount = (v: number, n: number) =>
    set({ denoms: COINS.map((c) => ({ value: c, count: c === v ? Math.max(0, Math.min(99, n)) : count(c) })).filter((d) => d.count > 0) });
  const buyIn = cfg.denoms.reduce((t, d) => t + d.value * d.count, 0);
  const ready = room.members.filter((m) => m.connected).length >= 2;
  const home = room.homes.find((h) => h.name === room.home) ?? room.homes[0];

  const share = () => shareInvite(room);
  const copy = () => navigator.clipboard?.writeText(room.code).then(() => toast('Room code copied'), () => {});

  return (
    <div className="start lobby">
      <Hero compact>
        <div className="kicker hero-kicker">Room code</div>
        <button className="lobby-code" onClick={copy} aria-label={`Copy room code ${room.code}`}>{room.code}</button>
        <h1 className="lobby-title">{room.title}</h1>
        <div className="lobby-actions">
          <button className="btn btn-sm hero-btn" onClick={share}>Invite friends</button>
          <button className="btn btn-sm hero-btn-ghost" onClick={() => (admin ? setEnding(true) : void leaveGame())}>{admin ? 'End game' : 'Leave'}</button>
        </div>
      </Hero>

      <div className="start-card lobby-body">
        {ending && (
          <div className="menu-confirm" role="alertdialog" aria-label="End the game">
            <b>End this game for everyone?</b>
            <div className="grid2">
              <button className="btn" onClick={() => setEnding(false)}>Cancel</button>
              <button className="btn btn-danger" onClick={() => act({ t: 'end' })}>End game</button>
            </div>
          </div>
        )}

        <section className="lobby-sec">
          <h2 className="lobby-h">Players <span>{room.members.length}/7</span></h2>
          <div className="menu-group">
            {room.members.map((m) => (
              <div key={m.id} className="menu-row" style={{ opacity: m.connected ? 1 : 0.5, cursor: 'default' }}>
                <Avatar avatar={m.avatar} name={m.name} size={34} />
                <span className="menu-txt">
                  <b>{m.id === you ? `${m.name} (You)` : m.name}</b>
                  {!m.connected && <small>Away</small>}
                </span>
                {m.id === room.adminId && <span className="role-tag">Admin</span>}
                {m.bot && <span className="role-tag role-bot">Bot</span>}
                {admin && m.bot && (
                  <button className="row-x" aria-label={`Remove ${m.name}`} onClick={() => act({ t: 'removeBot', to: m.id })}>×</button>
                )}
              </div>
            ))}
            {admin && room.members.length < 7 && (
              <button className="menu-row" onClick={() => act({ t: 'addBot' })}>
                <span className="menu-ic">+</span>
                <span className="menu-txt"><b>Add bot</b></span>
              </button>
            )}
          </div>
        </section>

        <fieldset disabled={!admin} className="lobby-fields">
          <section className="lobby-sec">
            <h2 className="lobby-h">Table</h2>
            <div className="menu-group lobby-table">
              <div className="lobby-preview" style={{ background: theme(home?.theme ?? '').scene }}>
                <span style={{ background: theme(home?.theme ?? '').felt, borderColor: theme(home?.theme ?? '').rail }} />
                <b>{room.home}</b>
              </div>
              {room.homes.length > 1 && (
                <div className="lobby-pick" role="group" aria-label="Home">
                  {room.homes.map((h) => (
                    <button key={h.name} className="pill" aria-pressed={h.name === room.home} onClick={() => act({ t: 'chooseHome', home: h.name })}>{h.name}</button>
                  ))}
                </div>
              )}
              <div className="lobby-swatches" role="group" aria-label="Theme">
                {THEME_NAMES.map((n) => {
                  const t = theme(n);
                  return (
                    <button key={n} className="swatch" aria-pressed={home?.theme === n} aria-label={n} title={n}
                      onClick={() => home && act({ t: 'homeTheme', home: home.name, theme: n })}>
                      <span style={{ background: t.felt, borderColor: t.rail }} />
                      <small>{n}</small>
                    </button>
                  );
                })}
              </div>
            </div>
          </section>

          <section className="lobby-sec">
            <h2 className="lobby-h">Game type</h2>
            <div className="seg seg4" role="group" aria-label="Game type">
              {VARIANTS.map(([v, label]) => (
                <button key={v} aria-pressed={cfg.variantMode === v} onClick={() => set({ variantMode: v })}>{label}</button>
              ))}
            </div>
          </section>

          <section className="lobby-sec">
            <h2 className="lobby-h">Starting coins <span>{buyIn} each</span></h2>
            <div className="coin-grid">
              {COINS.map((v) => (
                <div key={v} className={`coin-cell${count(v) ? ' on' : ''}`}>
                  <span className={`chip-coin chip-${v}`}>{v}</span>
                  <div className="stepper">
                    <button aria-label={`One fewer ${v} coin`} onClick={() => setCount(v, count(v) - 1)} disabled={!count(v)}>−</button>
                    <span>{count(v)}</span>
                    <button aria-label={`One more ${v} coin`} onClick={() => setCount(v, count(v) + 1)}>+</button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          <section className="lobby-sec">
            <h2 className="lobby-h">Rules</h2>
            <div className="menu-group">
              {RULES.map((r) => (
                <label key={r.key} className="menu-row rule-row">
                  <span className="menu-txt"><b>{r.label}</b></span>
                  <span className="rule-input">
                    {r.unit === '₹' && <em>₹</em>}
                    <input type="number" inputMode="numeric" min={r.min} value={cfg[r.key]} onChange={(e) => set({ [r.key]: Math.max(r.min, +e.target.value || 0) } as Partial<Config>)} />
                    {r.unit && r.unit !== '₹' && <em>{r.unit}</em>}
                  </span>
                </label>
              ))}
              <div className="menu-row rule-row">
                <span className="menu-txt"><b>Auto-approve Bank loans</b></span>
                <button type="button" className={`menu-toggle${cfg.autoApproveLoans ? ' on' : ''}`} role="switch" aria-checked={cfg.autoApproveLoans}
                  aria-label="Auto-approve Bank loans" onClick={() => set({ autoApproveLoans: !cfg.autoApproveLoans })}><span /></button>
              </div>
            </div>
          </section>
        </fieldset>
      </div>

      <div className="lobby-bar">
        {admin ? (
          <button className="btn btn-dark" disabled={dirty || !ready} onClick={() => act({ t: 'start' })}>
            {dirty ? 'Saving…' : ready ? 'Start game' : 'Waiting for players'}
          </button>
        ) : (
          <div className="lobby-wait">Waiting for {memberName(room.adminId)} to start</div>
        )}
      </div>
    </div>
  );
}
