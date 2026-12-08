import { Avatar } from '../components/Avatar';
import { Hero } from '../components/Hero';
import { leaveRoom, memberName } from '../lib/socket';
import { useApp } from '../lib/store';

const sign = (n: number) => (n > 0 ? `+${n}` : String(n));

/** The game has ended: final standings and who pays whom. */
export function GameOver() {
  const room = useApp((s) => s.room)!;
  const you = useApp((s) => s.you);
  const standings = [...room.members].filter((m) => !m.bot || m.net !== 0).sort((a, b) => b.net - a.net);
  const pays = room.settlement ?? [];
  const ended = room.endedAt ? new Date(room.endedAt).toLocaleDateString(undefined, { weekday: 'short', day: 'numeric', month: 'short' }) : '';

  const share = () => {
    const text = [`${room.title} · ${room.home}`, ...pays.map((p) => `${memberName(p.from)} pays ${memberName(p.to)} ₹${p.amount}`)].join('\n');
    if (navigator.share) navigator.share({ text }).catch(() => {});
    else window.open(`https://wa.me/?text=${encodeURIComponent(text)}`, '_blank', 'noopener');
  };

  return (
    <div className="start lobby">
      <Hero compact>
        <div className="prof-top"><button className="icon-btn" onClick={leaveRoom} aria-label="Back to home">‹</button><span className="prof-top-title">Results</span><span style={{ width: 44 }} /></div>
        <div className="kicker hero-kicker">Game over</div>
        <h1 className="display" style={{ fontSize: 30, lineHeight: 1.1, color: '#fff' }}>{room.title}</h1>
        <div style={{ fontSize: 13, opacity: 0.8 }}>{[room.home, `${room.roundNo} ${room.roundNo === 1 ? 'round' : 'rounds'}`, ended].filter(Boolean).join(' · ')}</div>
      </Hero>

      <div className="start-card" style={{ gap: 18 }}>
        <section style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
          <h2>Final standings</h2>
          <div className="menu-group">
            {standings.map((m, i) => (
              <div key={m.id} className="menu-row" style={{ cursor: 'default' }}>
                <span className="over-rank">{i + 1}</span>
                <Avatar avatar={m.avatar} name={m.name} size={34} />
                <span className="menu-txt">
                  <b>{m.id === you ? 'You' : m.name}</b>
                  <small>{m.balance} coins{m.bankLoan ? ` · owes Bank ${m.bankLoan}` : ''}{m.bot ? ' · Bot' : ''}</small>
                </span>
                <span className="over-net" style={{ color: m.net >= 0 ? '#1e6b3f' : '#b42318' }}>{sign(m.net)}</span>
              </div>
            ))}
          </div>
        </section>

        <section style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
          <h2>Settle up</h2>
          {pays.length === 0 ? (
            <div className="muted">Nobody owes anything.</div>
          ) : (
            <div className="menu-group">
              {pays.map((p, i) => (
                <div key={i} className="menu-row" style={{ cursor: 'default' }}>
                  <span className="menu-txt"><b>{p.from === you ? 'You' : memberName(p.from)} → {p.to === you ? 'You' : memberName(p.to)}</b><small>{p.amount} coins</small></span>
                  <span className="over-net">₹{p.amount}</span>
                </div>
              ))}
            </div>
          )}
        </section>

        <div className="lobby-bar over-bar" style={{ gridTemplateColumns: pays.length ? '1fr 1fr' : '1fr' }}>
          {pays.length > 0 && <button className="btn" onClick={share}>Share</button>}
          <button className="btn btn-dark" onClick={leaveRoom}>Done</button>
        </div>
      </div>
    </div>
  );
}
