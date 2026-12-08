import type { Avatar, Game, Profile, User } from './types';

const TOKEN_KEY = 'tp.token';

/** The API's origin when the app is hosted apart from it (e.g. Cloudflare Pages); empty means same origin. */
export const API_URL = (import.meta.env.VITE_API_URL ?? '').replace(/\/$/, '');

/** Server-relative media links (local disk storage) need the API origin in front. */
export const mediaUrl = (u?: string) => (u?.startsWith('/') ? API_URL + u : u);

export const getToken = () => localStorage.getItem(TOKEN_KEY) ?? '';
export const setToken = (t: string) => (t ? localStorage.setItem(TOKEN_KEY, t) : localStorage.removeItem(TOKEN_KEY));

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (body !== undefined) headers['Content-Type'] = 'application/json';

  const res = await fetch(API_URL + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
  const json = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, json?.error?.message ?? 'Something went wrong');
  return json.data as T;
}

interface Session {
  token: string;
  user: User;
}

const keep = (s: Session) => {
  setToken(s.token);
  return s.user;
};

export const api = {
  config: () => call<{ googleClientId: string; characters: number }>('GET', '/api/config'),
  signup: (email: string, password: string, name: string) =>
    call<Session>('POST', '/api/auth/signup', { email, password, name }).then(keep),
  login: (email: string, password: string) => call<Session>('POST', '/api/auth/login', { email, password }).then(keep),
  google: (credential: string) => call<Session>('POST', '/api/auth/google', { credential }).then(keep),
  me: () => call<User>('GET', '/api/me'),
  updateMe: (name: string, avatar: Avatar) => call<User>('PUT', '/api/me', { name, avatar }),
  uploadAvatar: (data: string, mime: string) => call<User>('POST', '/api/me/avatar', { data, mime }),
  profile: () => call<Profile>('GET', '/api/me/profile'),
  games: (offset: number) => call<Game[]>('GET', `/api/me/games?offset=${offset}`),
  ice: () => call<{ iceServers: RTCIceServer[] }>('GET', '/api/ice'),
};
