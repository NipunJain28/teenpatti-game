import { useState } from 'react';
import { act, memberName } from '../lib/socket';
import type { RoomView } from '../lib/types';

function Sheet({ title, body, children }: { title: string; body: string; children: React.ReactNode }) {
  return (
    <div className="scrim">
      <div className="sheet" role="dialog" aria-label={title}>
        <div className="display" style={{ fontSize: 24, lineHeight: 1.15 }}>{title}</div>
        <div style={{ fontSize: 14, lineHeight: 1.45, color: '#4a3b2a' }}>{body}</div>
        {children}
      </div>
    </div>
  );
}

/** Out of coins: ask a friend, ask the Bank, or pack. */
function OutOfCoins({ room, you, need }: { room: RoomView; you: string; need: number }) {
  const me = room.members.find((m) => m.id === you)!;
  const left = room.config.loanLimit - me.bankLoan;
  const [amount, setAmount] = useState(Math.max(need - me.balance, Math.min(left, 50)));
  const [lender, setLender] = useState(room.members.find((m) => m.id !== you && m.balance > 0)?.id ?? '');
  const waiting = room.loans?.some((l) => l.from === you && l.status === 'pending');
  const inBetting = room.round?.phase === 'betting';

  return (
    <Sheet title="You're out of coins" body={`You need ${need} and have ${me.balance}. Borrow from the Bank (up to ${left} more) or a friend, or pack.`}>
      {waiting && <div style={{ fontWeight: 700 }}>Waiting for {memberName(room.adminId)} (runs the Bank) to approve your loan…</div>}
      <label className="field">Amount
        <input className="input" type="number" min={1} value={amount} onChange={(e) => setAmount(+e.target.value)} />
      </label>
      <div className="grid2">
        <button className="btn btn-dark" disabled={left < amount || amount < 1} onClick={() => act({ t: 'loan', amount })}>Bank loan</button>
        <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <select className="input" aria-label="Friend to ask" value={lender} onChange={(e) => setLender(e.target.value)} style={{ height: 40 }}>
            {room.members.filter((m) => m.id !== you).map((m) => <option key={m.id} value={m.id}>{m.name} ({m.balance})</option>)}
          </select>
          <button className="btn btn-sm" disabled={!lender || amount < 1} onClick={() => act({ t: 'borrow', lender, amount })}>Ask friend</button>
        </div>
      </div>
      <button className="btn" onClick={() => act(room.round?.phase === 'boot' ? { t: 'act', act: 'boot', pay: false } : { t: 'act', act: 'pack' })}>
        {inBetting ? 'Pack' : 'Sit out this round'}
      </button>
    </Sheet>
  );
}

/** Every pop-up the table can need, highest priority first. */
export function Prompts({ room, you }: { room: RoomView; you: string }) {
  const rd = room.round;
  const me = room.members.find((m) => m.id === you);
  if (!me) return null;

  const lenderAsk = room.loans?.find((l) => l.kind === 'friend' && l.lender === you);
  if (lenderAsk) {
    return (
      <Sheet title={`${memberName(lenderAsk.from)} wants to borrow ${lenderAsk.amount}`} body={`You have ${me.balance} coins. If it isn't paid back, it's settled when the game ends.`}>
        <div className="grid2">
          <button className="btn" onClick={() => act({ t: 'lendReply', reqId: lenderAsk.id, approve: false })}>Say no</button>
          <button className="btn btn-dark" onClick={() => act({ t: 'lendReply', reqId: lenderAsk.id, approve: true })}>Lend {lenderAsk.amount}</button>
        </div>
      </Sheet>
    );
  }



  if (!rd) return null;
  const legal = rd.legal;

  if (legal.replySideShowFrom) {
    return (
      <Sheet title={`${memberName(legal.replySideShowFrom)} asks for a side show`} body="If you accept, you two compare cards privately and the lower hand packs. On a tie, they pack.">
        <div className="grid2">
          <button className="btn" onClick={() => act({ t: 'act', act: 'sideshowReply', accept: false })}>Deny</button>
          <button className="btn btn-dark" onClick={() => act({ t: 'act', act: 'sideshowReply', accept: true })}>Accept</button>
        </div>
      </Sheet>
    );
  }

  const need = legal.bootDue || (legal.myTurn ? legal.minNeeded : 0);
  if (need > 0 && me.balance < need) return <OutOfCoins room={room} you={you} need={need} />;

  if (legal.bootDue) {
    return (
      <Sheet title={`Boot for round ${room.roundNo}`} body={`Put ${legal.bootDue} coins in the pot to get dealt in. If you skip it, you sit out this round.`}>
        <div className="grid2">
          <button className="btn" onClick={() => act({ t: 'act', act: 'boot', pay: false })}>Pack this round</button>
          <button className="btn btn-dark" onClick={() => act({ t: 'act', act: 'boot', pay: true })}>Pay boot {legal.bootDue}</button>
        </div>
      </Sheet>
    );
  }

  return null;
}
