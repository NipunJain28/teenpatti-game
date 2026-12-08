import { API_URL, getToken } from './api';
import { takeInvite } from './invite';
import { getState, setState, showBankNote, toast } from './store';
import type { ChatMsg, GameEvent, RoomView } from './types';

type Out = Record<string, unknown> & { t: string };
type Reply = { t: 'ack' | 'error'; id: string; error?: string; reason?: string };

const ROOM_KEY = 'tp.room';

let ws: WebSocket | null = null;
let seq = 0;
let retry = 0;
let pingTimer = 0;
const pending = new Map<string, (r: Reply) => void>();
const rtcHandlers = new Set<(from: string, data: unknown) => void>();

export const onRtc = (h: (from: string, data: unknown) => void) => {
  rtcHandlers.add(h);
  return () => rtcHandlers.delete(h);
};

function url() {
  if (API_URL) return `${API_URL.replace(/^http/, 'ws')}/ws`;
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${location.host}/ws`;
}

/** Sends a message and resolves with the server's ack; rejects with its error text. */
export function send(msg: Out): Promise<void> {
  return new Promise((resolve, reject) => {
    if (!ws || ws.readyState !== WebSocket.OPEN) return reject(new Error('Reconnecting…'));
    const id = String(++seq);
    pending.set(id, (r) => (r.t === 'ack' ? resolve() : reject(new Error(r.error ?? 'Failed'))));
    ws.send(JSON.stringify({ ...msg, id }));
  });
}

/** send() that shows failures as a toast instead of throwing. */
export const act = (msg: Out) => send(msg).catch((e: Error) => toast(e.message));

export function connect() {
  if (ws && ws.readyState <= WebSocket.OPEN) return;
  const sock = new WebSocket(url());
  ws = sock;

  sock.onopen = async () => {
    retry = 0;
    setState({ connected: true });
    clearInterval(pingTimer);
    pingTimer = window.setInterval(() => send({ t: 'ping' }).catch(() => {}), 25_000);
    try {
      await send({ t: 'auth', token: getToken() });
      const invite = takeInvite();
      if (invite) {
        await send({ t: 'join', code: invite }).catch((e: Error) => toast(e.message));
        return;
      }
      const code = localStorage.getItem(ROOM_KEY);
      // Forget the room only when the server refuses it, not when the connection drops.
      if (code) await send({ t: 'join', code }).catch(() => ws?.readyState === WebSocket.OPEN && localStorage.removeItem(ROOM_KEY));
    } catch (e) {
      toast((e as Error).message);
    }
  };

  sock.onmessage = (ev) => ws === sock && handle(JSON.parse(ev.data));

  sock.onclose = () => {
    // A socket we replaced on purpose must not touch the new one's state.
    if (ws !== sock) return;
    setState({ connected: false });
    clearInterval(pingTimer);
    pending.forEach((cb) => cb({ t: 'error', id: '', error: 'Connection lost' }));
    pending.clear();
    ws = null;
    if (!getToken()) return;
    retry = Math.min(retry + 1, 6);
    setTimeout(connect, 250 * 2 ** retry);
  };
}

export function disconnect() {
  const s = ws;
  ws = null;
  s?.close();
}

function handle(m: Record<string, unknown>) {
  switch (m.t) {
    case 'ack':
    case 'error': {
      const cb = pending.get(m.id as string);
      if (cb) {
        pending.delete(m.id as string);
        cb(m as unknown as Reply);
      } else if (m.t === 'error') toast(m.error as string);
      return;
    }
    case 'welcome':
      localStorage.setItem(ROOM_KEY, m.code as string);
      setState({ you: m.you as string, chat: (m.history as ChatMsg[]) ?? [], unread: 0 });
      return;
    case 'state':
      setState({ room: m.room as RoomView });
      return;
    case 'chat': {
      const msg = m.msg as ChatMsg;
      if (msg.tag === 'bank' && msg.text) showBankNote(msg.text);
      setState((s) => ({
        chat: [...s.chat.slice(-199), msg],
        unread: s.chatOpen || msg.kind === 'system' ? s.unread : s.unread + 1,
      }));
      return;
    }
    case 'events':
      setState({ lastEvents: m.events as GameEvent[] });
      return;
    case 'rtc':
      rtcHandlers.forEach((h) => h(m.from as string, m.data));
      return;
  }
}

/** Leave for good (the admin leaving ends the game), then go home. */
export async function leaveGame() {
  await send({ t: 'leave' }).catch(() => {});
  leaveRoom();
}

export function leaveRoom() {
  localStorage.removeItem(ROOM_KEY);
  setState({ room: null, chat: [], you: '' });
  disconnect();
  connect();
}

export const memberName = (id: string) => getState().room?.members.find((m) => m.id === id)?.name ?? 'Someone';
