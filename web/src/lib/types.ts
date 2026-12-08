// Mirrors the Go server's JSON (server/internal/room, engine, store).

export interface Avatar {
  kind: 'character' | 'google' | 'upload';
  character?: string;
  color?: string;
  url?: string;
}

export interface User {
  id: string;
  email: string;
  name: string;
  avatar: Avatar;
  googlePicture?: string;
  hasPassword: boolean;
}

export interface Card {
  rank: number;
  suit: 's' | 'h' | 'd' | 'c';
}

export type Variant = 'classic' | 'ak47' | 'muflis';
export type Phase = 'boot' | 'betting' | 'sideshow' | 'ended';
export type PStatus = 'waiting' | 'active' | 'packed' | 'sitout';

export interface Legal {
  bootDue: number;
  canSee: boolean;
  canPack: boolean;
  myTurn: boolean;
  chaal: number;
  raise: number;
  sideShow: number;
  show: number;
  minNeeded: number;
  replySideShowFrom: string;
}

export interface PlayerView {
  id: string;
  balance: number;
  status: PStatus;
  seen: boolean;
  invested: number;
  dealt: boolean;
  cards: Card[] | null;
}

export interface Result {
  reason: 'last-standing' | 'show' | 'pot-limit' | 'not-enough-players';
  winners: string[];
  payouts: Record<string, number>;
  hands: Record<string, string>;
}

export interface RoundView {
  phase: Phase;
  variant: Variant;
  dealer: string;
  turn: string;
  stake: number;
  pot: number;
  potLimit: number;
  boot: number;
  players: PlayerView[];
  sideShow: { from: string; to: string } | null;
  result: Result | null;
  legal: Legal;
}

export interface Denom {
  value: number;
  count: number;
}

export interface Config {
  denoms: Denom[];
  boot: number;
  potLimit: number;
  loanLimit: number;
  autoApproveLoans: boolean;
  variantMode: 'classic' | 'ak47' | 'muflis' | 'dealer';
  turnSeconds: number;
  seenCanShowBlind: boolean;
}

export interface MemberView {
  id: string;
  name: string;
  avatar: Avatar;
  color: string;
  connected: boolean;
  balance: number;
  buyIn: number;
  bankLoan: number;
  friendDebt: number;
  net: number;
  sittingOut: boolean;
  bot?: boolean;
  left?: boolean;
}

export interface Home {
  name: string;
  theme: string;
}

export interface LoanRequest {
  id: string;
  kind: 'bank' | 'friend';
  from: string;
  lender?: string;
  amount: number;
  status: string;
}

export interface RoomView {
  code: string;
  title: string;
  adminId: string;
  status: 'lobby' | 'playing' | 'paused' | 'ended';
  home: string;
  theme: string;
  homes: Home[];
  config: Config;
  members: MemberView[];
  roundNo: number;
  dealerId: string;
  nextVariant: Variant;
  round: RoundView | null;
  deadline: number;
  loans: LoanRequest[] | null;
  debts: { from: string; to: string; amount: number }[] | null;
  settlement: { from: string; to: string; amount: number }[] | null;
  endAfterRound?: boolean;
  endedAt?: string;
}

export interface ChatMsg {
  id: string;
  kind: 'text' | 'voice' | 'system';
  from?: string;
  text?: string;
  url?: string;
  secs?: number;
  tag?: 'bank';
  at: string;
}

export interface GameEvent {
  type: string;
  player?: string;
  amount?: number;
  kind?: string;
  from?: string;
  to?: string;
  loser?: string;
  reason?: string;
}

export interface Stats {
  games: number;
  roundsPlayed: number;
  roundsWon: number;
  totalNet: number;
  biggestWin: number;
  bestHand: number;
}

export interface Game {
  room: string;
  title: string;
  home: string;
  date: string;
  net: number;
  roundsPlayed: number;
  roundsWon: number;
  players: string[];
  live: boolean;
}

export interface LeaderRow {
  userId: string;
  name: string;
  avatar: Avatar;
  games: number;
  roundsWon: number;
  totalNet: number;
}

export interface Profile {
  user: User;
  stats: Stats;
  games: Game[];
  leaderboard: LeaderRow[];
}

export const HAND_NAMES = ['', 'High card', 'Pair', 'Color', 'Sequence', 'Pure sequence', 'Trail'];
