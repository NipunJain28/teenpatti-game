import type { RoomView } from './types';

const KEY = 'tp.invite';

// Keep the room from an invite link (it survives sign-in), and tidy the address bar.
const fromLink = new URLSearchParams(location.search).get('room')?.trim().toUpperCase();
if (fromLink) {
  sessionStorage.setItem(KEY, fromLink);
  history.replaceState(history.state, '', location.pathname);
}

/** The room code from an invite link not yet joined; reading it uses it up. */
export function takeInvite(): string {
  const code = sessionStorage.getItem(KEY) ?? '';
  sessionStorage.removeItem(KEY);
  return code;
}

export function shareInvite(room: Pick<RoomView, 'title' | 'code'>) {
  const url = `${location.origin}/?room=${room.code}`;
  const text = `Join my Teen Patti game "${room.title}" (code ${room.code})`;
  if (navigator.share) navigator.share({ text, url }).catch(() => {});
  else window.open(`https://wa.me/?text=${encodeURIComponent(`${text}: ${url}`)}`, '_blank', 'noopener');
}

/** Instagram, Facebook and similar in-app browsers block Google sign-in. */
export const inAppBrowser = /Instagram|FBAN|FBAV|FB_IAB|Line\/|Snapchat|LinkedInApp/i.test(navigator.userAgent);
