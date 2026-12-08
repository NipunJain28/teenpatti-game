import { useSyncExternalStore } from 'react';
import type { ChatMsg, GameEvent, RoomView, User } from './types';

export interface AppState {
  user: User | null;
  connected: boolean;
  you: string;
  room: RoomView | null;
  chat: ChatMsg[];
  unread: number;
  chatOpen: boolean;
  toast: string;
  lastEvents: GameEvent[];
  bankNote: string;
}

let state: AppState = {
  user: null,
  connected: false,
  you: '',
  room: null,
  chat: [],
  unread: 0,
  chatOpen: false,
  toast: '',
  lastEvents: [],
  bankNote: '',
};

const listeners = new Set<() => void>();

export function setState(patch: Partial<AppState> | ((s: AppState) => Partial<AppState>)) {
  const next = typeof patch === 'function' ? patch(state) : patch;
  state = { ...state, ...next };
  listeners.forEach((l) => l());
}

export const getState = () => state;

const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};

/** Subscribe to one slice; components re-render only when that slice changes. */
export function useApp<T>(select: (s: AppState) => T): T {
  return useSyncExternalStore(subscribe, () => select(state));
}

let bankTimer = 0;
/** Shows a Bank outcome on the table for a few seconds. */
export function showBankNote(text: string) {
  setState({ bankNote: text });
  clearTimeout(bankTimer);
  bankTimer = window.setTimeout(() => setState({ bankNote: '' }), 6000);
}

let toastTimer = 0;
export function toast(msg: string) {
  setState({ toast: msg.charAt(0).toUpperCase() + msg.slice(1) });
  clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => setState({ toast: '' }), 3500);
}
