import { useState } from 'react';
import { act, memberName } from '../lib/socket';
import type { RoomView } from '../lib/types';

const sign = (n: number) => (n > 0 ? `+${n}` : String(n));

export function BankSheet({ room, you, onClose }: { room: RoomView; you: string; onClose: () => void }) {
  const me = room.members.find((m) => m.id === you)!;
  const [amount, setAmount] = useState(50);
  const [lender, setLender] = useState(room.members.find((m) => m.id !== you)?.id ?? '');
  const myDebts = room.debts?.filter((d) => d.from === you) ?? [];
  const admin = room.adminId === you;
  const bankAsks = room.loans?.filter((l) => l.kind === 'bank') ?? [];

  const shareText = () =>
    [`${room.title} · ${room.home}`, ...(room.settlement ?? []).map((p) => `${memberName(p.from)} pays ${memberName(p.to)} ₹${p.amount}`)].join('\n');

  const share = () => {
    const text = shareText();
    if (navigator.share) navigator.share({ text }).catch(() => {});
    else window.open(`https://wa.me/?text=${encodeURIComponent(text)}`, '_blank', 'noopener');
  };

  return (
    <div className="scrim scrim-top" onClick={onClose}>
      <div className="sheet" onClick={(e) => e.stopPropagation()} role="dialog" aria-label="Bank">
        <div className="row">
          <div className="grow">
            <div className="kicker">The Bank · {room.home}</div>
            <h2 className="display" style={{ fontSize: 26 }}>Coins &amp; loans</h2>
          </div>
          <button className="icon-btn" style={{ color: '#1a1208', borderColor: '#1a1208' }} onClick={onClose} aria-label="Close">✕</button>
        </div>

        <div className="card-box" style={{ overflowX: 'auto' }}>
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 14 }}>
            <thead>
              <tr style={{ background: '#f5eddc', fontSize: 11, color: '#5c4a35' }}>
                {['Player', 'Buy-in', 'Bank', 'Friends', 'Now', 'Net'].map((h, i) => (
                  <th key={h} style={{ padding: '8px 10px', textAlign: i ? 'right' : 'left' }}>{h}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {room.members.map((m) => (
                <tr key={m.id} style={{ borderTop: '1px solid #f0e8d8', fontWeight: m.id === you ? 800 : 500 }}>
                  <td style={{ padding: '9px 10px' }}>{m.id === you ? 'You' : m.name}</td>
                  <td style={{ textAlign: 'right', padding: '0 10px' }}>{m.buyIn}</td>
                  <td style={{ textAlign: 'right', padding: '0 10px' }}>{m.bankLoan}</td>
                  <td style={{ textAlign: 'right', padding: '0 10px' }}>{m.friendDebt}</td>
                  <td style={{ textAlign: 'right', padding: '0 10px' }}>{m.balance}</td>
                  <td style={{ textAlign: 'right', padding: '0 10px', color: m.net >= 0 ? '#1e6b3f' : '#b42318', fontWeight: 800 }}>{sign(m.net)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <div className="muted" style={{ fontSize: 12 }}>Nets add up to 0 · 1 coin = ₹1 · coins in the current pot count as yours until the round ends</div>

        {bankAsks.length > 0 && (
          <section style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <h2>Asked from the Bank</h2>
            {bankAsks.map((l) => (
              <div key={l.id} className="card-box row" style={{ padding: '10px 12px' }}>
                <span className="grow"><b>{l.from === you ? 'You' : memberName(l.from)}</b> asked for <b>{l.amount}</b></span>
                {admin ? (
                  <>
                    <button className="btn btn-sm" onClick={() => act({ t: 'loanDecision', reqId: l.id, approve: false })}>Reject</button>
                    <button className="btn btn-sm btn-dark" onClick={() => act({ t: 'loanDecision', reqId: l.id, approve: true })}>Approve</button>
                  </>
                ) : (
                  <span className="muted" style={{ fontSize: 12 }}>waiting for {memberName(room.adminId)}</span>
                )}
              </div>
            ))}
          </section>
        )}

        <h2>Borrow or pay back</h2>
        <label className="field">Amount
          <input className="input" type="number" min={1} value={amount} onChange={(e) => setAmount(+e.target.value)} />
        </label>
        <div className="grid2">
          <button className="btn btn-dark" onClick={() => act({ t: 'loan', amount })}>Ask the Bank</button>
          <button className="btn" disabled={me.bankLoan < 1} onClick={() => act({ t: 'repay', to: 'bank', amount: Math.min(amount, me.bankLoan) })}>
            Repay Bank ({me.bankLoan})
          </button>
        </div>
        <div className="row">
          <select className="input grow" aria-label="Friend" value={lender} onChange={(e) => setLender(e.target.value)}>
            {room.members.filter((m) => m.id !== you).map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
          </select>
          <button className="btn btn-sm" onClick={() => act({ t: 'borrow', lender, amount })}>Ask friend</button>
        </div>
        {myDebts.map((d) => (
          <div key={d.to} className="row card-box" style={{ padding: 10 }}>
            <span className="grow">You owe {memberName(d.to)} {d.amount}</span>
            <button className="btn btn-sm" onClick={() => act({ t: 'repay', to: d.to, amount: Math.min(amount, d.amount) })}>Pay back</button>
          </div>
        ))}

        <h2>Settle up ({room.settlement?.length ?? 0} payments)</h2>
        {(room.settlement ?? []).map((p, i) => (
          <div key={i} className="row card-box" style={{ padding: 12 }}>
            <span className="grow"><b>{memberName(p.from)}</b> pays <b>{memberName(p.to)}</b></span>
            <span className="display" style={{ fontSize: 20 }}>₹{p.amount}</span>
          </div>
        ))}
        <button className="btn btn-dark" onClick={share}>Share on WhatsApp</button>
      </div>
    </div>
  );
}
