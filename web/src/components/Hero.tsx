import type { ReactNode } from 'react';
import type { Card } from '../lib/types';
import { PlayingCard } from './PlayingCard';

const FAN: { card: Card; turn: number; shift: number; drop: number }[] = [
  { card: { rank: 14, suit: 's' }, turn: -14, shift: -46, drop: 10 },
  { card: { rank: 14, suit: 'h' }, turn: 0, shift: 0, drop: 0 },
  { card: { rank: 14, suit: 'd' }, turn: 14, shift: 46, drop: 10 },
];

/** The green-felt header shared by the start, home and profile screens. */
export function Hero({ children, cards = false, compact = false }: { children: ReactNode; cards?: boolean; compact?: boolean }) {
  return (
    <header className={`hero${compact ? ' hero-compact' : ''}`}>
      {cards && (
        <div className="hero-fan" aria-hidden="true">
          {FAN.map((f, i) => (
            <div key={i} className="hero-card" style={{ transform: `translateX(calc(-50% + ${f.shift}px)) translateY(${f.drop}px) rotate(${f.turn}deg)` }}>
              <PlayingCard card={f.card} size="lg" delay={120 + i * 110} />
            </div>
          ))}
        </div>
      )}
      {children}
    </header>
  );
}
