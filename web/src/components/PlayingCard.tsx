import { memo } from 'react';
import type { Card } from '../lib/types';

const RANK: Record<number, string> = { 11: 'J', 12: 'Q', 13: 'K', 14: 'A' };
const SUIT: Record<Card['suit'], string> = { s: '♠', h: '♥', d: '♦', c: '♣' };
const SUIT_NAME: Record<Card['suit'], string> = { s: 'spades', h: 'hearts', d: 'diamonds', c: 'clubs' };

export const cardText = (c: Card) => `${RANK[c.rank] ?? c.rank}${SUIT[c.suit]}`;

interface Props {
  card: Card | null;
  size?: 'sm' | 'md' | 'lg';
  delay?: number;
}

/** A face-down card flips to its face when `card` arrives. */
export const PlayingCard = memo(function PlayingCard({ card, size = 'md', delay = 0 }: Props) {
  const red = card && (card.suit === 'h' || card.suit === 'd');
  const label = card ? `${RANK[card.rank] ?? card.rank} of ${SUIT_NAME[card.suit]}` : 'Face-down card';
  return (
    <div className={`card card-${size}${card ? ' card-up' : ''}`} style={{ animationDelay: `${delay}ms` }} role="img" aria-label={label}>
      <div className="card-inner">
        <div className="card-back" />
        <div className="card-face" style={{ color: red ? '#c0392b' : '#111' }}>
          {card && (
            <>
              <span className="card-rank">{RANK[card.rank] ?? card.rank}</span>
              <span className="card-suit">{SUIT[card.suit]}</span>
            </>
          )}
        </div>
      </div>
    </div>
  );
});
