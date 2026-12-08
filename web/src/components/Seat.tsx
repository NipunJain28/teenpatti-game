import { memo } from 'react';
import { Avatar } from './Avatar';
import { PlayingCard } from './PlayingCard';
import type { MemberView, PlayerView } from '../lib/types';

/** Turn countdown drawn as an SVG ring; restarts whenever the deadline changes. */
export const TimerRing = memo(function TimerRing({ deadline, color }: { deadline: number; color: string }) {
  const left = Math.max(0, deadline - Date.now());
  if (!left) return null;
  return (
    <svg className="ring" viewBox="0 0 100 100" aria-hidden="true" key={deadline}>
      <circle cx="50" cy="50" r="47" fill="none" stroke="rgba(0,0,0,.35)" strokeWidth="6" />
      <circle cx="50" cy="50" r="47" fill="none" stroke={color} strokeWidth="6" pathLength={100} strokeDasharray="100"
        transform="rotate(-90 50 50)" style={{ animation: `ring ${left}ms linear forwards` }} />
      <style>{'@keyframes ring{to{stroke-dashoffset:100}}'}</style>
    </svg>
  );
});

interface Props {
  member: MemberView;
  player?: PlayerView;
  x: number;
  y: number;
  isYou: boolean;
  isDealer: boolean;
  isTurn: boolean;
  deadline: number;
  accent: string;
  speaking: boolean;
  won?: number;
  hand?: string;
}

export const Seat = memo(function Seat({ member, player, x, y, isYou, isDealer, isTurn, deadline, accent, speaking, won, hand }: Props) {
  const status = player?.status;
  const out = status === 'packed' || status === 'sitout' || !member.connected;
  const tag = !player ? 'Next round' : status === 'packed' ? 'Packed' : status === 'sitout' ? 'Sitting out' : status === 'waiting' ? 'Boot…' : player.seen ? 'Seen' : 'Blind';

  return (
    <div className="seat" style={{ left: `${x}%`, top: `${y}%`, opacity: out ? 0.5 : 1 }}>
      <div style={{ position: 'relative' }} className={speaking ? 'speaking' : undefined}>
        <Avatar avatar={member.avatar} name={member.name} size={46} ring={isTurn ? accent : 'rgba(255,255,255,.25)'} />
        {isTurn && deadline > 0 && <TimerRing deadline={deadline} color={accent} />}
        {isDealer && <span className="dealer" aria-label="Dealer">D</span>}
      </div>
      <span className="name">{isYou ? 'You' : member.name}{member.bot ? ' · Bot' : member.connected ? '' : ' · Away'}</span>
      <span className="coins" style={{ color: accent }}>{won ? `+${won}` : `${member.balance} coins`}</span>
      <span className={`tag${player?.seen && status === 'active' ? ' tag-seen' : ''}`}>{hand ?? tag}</span>
      {!isYou && player?.dealt && (
        <span className="mini-cards">
          {(player.cards ?? [null, null, null]).map((c, i) => <PlayingCard key={i} card={c} size="sm" delay={i * 60} />)}
        </span>
      )}
    </div>
  );
});
