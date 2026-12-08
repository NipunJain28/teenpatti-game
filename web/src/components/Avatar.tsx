import { memo } from 'react';
import { mediaUrl } from '../lib/api';
import type { Avatar as AvatarT } from '../lib/types';

// 16 illustrated characters; the server stores only "c01".."c16" and a background colour.
type HairStyle = 'crop' | 'quiff' | 'long' | 'bob' | 'bun' | 'curls' | 'bald' | 'turban' | 'cap' | 'braid' | 'spiky' | 'wavy';
type Extra = 'glasses' | 'shades' | 'moustache' | 'beard' | 'stubble' | 'bindi' | 'earrings' | 'nosering';

interface Look {
  skin: string;
  hair: string;
  shirt: string;
  style: HairStyle;
  extras?: Extra[];
  facial?: string; // beard colour when the hair is hidden, e.g. under a turban
}

const LOOKS: Look[] = [
  { skin: '#e8b48a', hair: '#2b1d14', shirt: '#2f5d8a', style: 'quiff', extras: ['moustache'] },
  { skin: '#c98d5e', hair: '#1c1412', shirt: '#b8325a', style: 'long', extras: ['bindi', 'earrings'] },
  { skin: '#f0c8a0', hair: '#4a2c1a', shirt: '#3d7a55', style: 'curls', extras: ['glasses'] },
  { skin: '#8a5a3c', hair: '#151110', shirt: '#6b4ea0', style: 'bald', extras: ['beard'] },
  { skin: '#dba67c', hair: '#c0392b', shirt: '#f1f1f1', style: 'turban', extras: ['beard'], facial: '#2b1d14' },
  { skin: '#f3cfae', hair: '#5b3a24', shirt: '#e07a2f', style: 'bun', extras: ['earrings'] },
  { skin: '#b97f55', hair: '#1d1d1d', shirt: '#222831', style: 'cap', extras: ['shades', 'stubble'] },
  { skin: '#e9b98f', hair: '#7a4a2a', shirt: '#2a9d8f', style: 'wavy' },
  { skin: '#7a4b31', hair: '#120d0b', shirt: '#d4a017', style: 'braid', extras: ['nosering'] },
  { skin: '#deae84', hair: '#6d6d6d', shirt: '#4a6fa5', style: 'crop', extras: ['glasses', 'moustache'] },
  { skin: '#f6d2b4', hair: '#a0522d', shirt: '#8e44ad', style: 'bob', extras: ['bindi'] },
  { skin: '#c48a60', hair: '#1a1a1a', shirt: '#c0392b', style: 'spiky', extras: ['stubble'] },
  { skin: '#e4ad80', hair: '#1f4e8c', shirt: '#f5f0e6', style: 'turban', extras: ['moustache'], facial: '#2b1d14' },
  { skin: '#8f5d3e', hair: '#2b1d14', shirt: '#16a085', style: 'bun', extras: ['glasses'] },
  { skin: '#d9a273', hair: '#0f0f0f', shirt: '#34495e', style: 'crop', extras: ['beard'] },
  { skin: '#f2c9a3', hair: '#d9d4cc', shirt: '#7f8c8d', style: 'wavy', extras: ['glasses', 'moustache'] },
];

export const CHARACTER_IDS = LOOKS.map((_, i) => `c${String(i + 1).padStart(2, '0')}`);
export const AVATAR_COLORS = ['#ffd166', '#8ecae6', '#b7e4c7', '#ffafcc', '#cdb4db', '#f4a261', '#90e0ef', '#e9edc9'];

// Hair that sits behind the head (long styles) is drawn before the face.
function HairBack({ l }: { l: Look }) {
  switch (l.style) {
    case 'long':
      return <path d="M17 30c0-11 7-18 15-18s15 7 15 18v18c0 2-2 3-4 2l-3-2V31H24v17l-3 2c-2 1-4 0-4-2z" fill={l.hair} />;
    case 'braid':
      return <g fill={l.hair}><path d="M18 30c0-11 6-17 14-17s14 6 14 17v8H18z" /><circle cx="44" cy="42" r="3.4" /><circle cx="45" cy="48" r="3" /><circle cx="45.5" cy="53" r="2.6" /></g>;
    case 'bob':
      return <path d="M17 31c0-11 7-18 15-18s15 7 15 18v9c0 2-2 3-4 3H21c-2 0-4-1-4-3z" fill={l.hair} />;
    case 'wavy':
      return <path d="M18 30c0-10 6-16 14-16s14 6 14 16v6c-2 2-4 2-5 0V30H23v6c-1 2-3 2-5 0z" fill={l.hair} />;
    default:
      return null;
  }
}

function HairFront({ l }: { l: Look }) {
  const h = l.hair;
  switch (l.style) {
    case 'crop':
      return <path d="M19 26c0-8 6-13 13-13s13 5 13 13c-2-3-6-5-13-5s-11 2-13 5z" fill={h} />;
    case 'quiff':
      return <path d="M19 27c-1-9 5-15 13-15 4 0 8 1 10 4 2 2 3 6 3 11-3-4-7-6-12-6-6 0-10 2-14 6z" fill={h} />;
    case 'long':
    case 'bob':
      return <path d="M19 28c0-9 6-14 13-14s13 5 13 14c-6-2-10-5-12-9-3 5-8 8-14 9z" fill={h} />;
    case 'bun':
      return <g fill={h}><circle cx="32" cy="10.5" r="5.5" /><path d="M19 27c0-8 6-13 13-13s13 5 13 13c-3-4-8-6-13-6s-10 2-13 6z" /></g>;
    case 'curls':
      return <g fill={h}>{[[21, 22], [25, 16.5], [32, 14], [39, 16.5], [43, 22], [28, 19], [36, 19]].map(([x, y]) => <circle key={`${x}${y}`} cx={x} cy={y} r="5.2" />)}</g>;
    case 'turban':
      return <g><path d="M17 26c0-9 7-15 15-15s15 6 15 15c-4-2-9-3-15-3s-11 1-15 3z" fill={h} /><path d="M20 22c5-5 12-7 24-2M22 17c6-3 12-3 20 1" stroke="rgba(0,0,0,.18)" strokeWidth="1.4" fill="none" /><circle cx="32" cy="20" r="2" fill="#f2b84b" /></g>;
    case 'cap':
      return <g fill={h}><path d="M18 25c0-8 6-13 14-13s14 5 14 13z" /><path d="M30 24h22c1 0 1 3 0 3H32z" /></g>;
    case 'braid':
      return <path d="M19 27c0-8 6-13 13-13s13 5 13 13c-4-3-8-5-13-5-2 0-3 0-4 1-3 1-6 2-9 4z" fill={h} />;
    case 'spiky':
      return <path d="M19 27l1-8 3 3 2-7 3 4 4-6 3 5 4-4 1 6 4-1-1 8c-4-3-8-4-13-4s-8 1-11 4z" fill={h} />;
    case 'wavy':
      return <path d="M19 27c0-8 5-13 13-13s13 5 13 13c-2-2-4-2-6 0-2-2-5-2-7 0-2-2-5-2-7 0-2-2-4-2-6 0z" fill={h} />;
    default:
      return null;
  }
}

function Extras({ l }: { l: Look }) {
  const fx = l.extras ?? [];
  const face = l.facial ?? (l.hair === '#d9d4cc' ? '#b8b2a8' : l.hair);
  return (
    <>
      {fx.includes('stubble') && <path d="M22 36c2 7 6 10 10 10s8-3 10-10c-2 3-5 4-10 4s-8-1-10-4z" fill={face} opacity=".28" />}
      {fx.includes('beard') && <path d="M21 33c1 10 6 14 11 14s10-4 11-14c-2 4-5 5-8 5h-6c-3 0-6-1-8-5z" fill={face} />}
      {fx.includes('moustache') && <path d="M26.5 37.2c2.4-2 4.2-2 5.5-.8 1.3-1.2 3.1-1.2 5.5.8-2.2.6-4 .6-5.5-.2-1.5.8-3.3.8-5.5.2z" fill={face} />}
      {fx.includes('glasses') && <g fill="rgba(255,255,255,.25)" stroke="#2b2b2b" strokeWidth="1.3"><rect x="22.5" y="27.5" width="8" height="6" rx="2.6" /><rect x="33.5" y="27.5" width="8" height="6" rx="2.6" /><path d="M30.5 30h3" fill="none" /></g>}
      {fx.includes('shades') && <g fill="#161616"><rect x="22" y="27.5" width="9" height="6" rx="2.6" /><rect x="33" y="27.5" width="9" height="6" rx="2.6" /><rect x="30" y="29" width="4" height="1.5" /></g>}
      {fx.includes('bindi') && <circle cx="32" cy="24.5" r="1.3" fill="#d62839" />}
      {fx.includes('earrings') && <g fill="#f2b84b"><circle cx="19.2" cy="35.5" r="1.6" /><circle cx="44.8" cy="35.5" r="1.6" /></g>}
      {fx.includes('nosering') && <circle cx="34.2" cy="34.6" r="1.1" fill="none" stroke="#f2b84b" strokeWidth=".9" />}
    </>
  );
}

const Character = memo(function Character({ id, color }: { id: string; color: string }) {
  const n = Math.max(1, Math.min(LOOKS.length, Number(id.slice(1)) || 1));
  const l = LOOKS[n - 1]!;
  const hidesEyes = l.extras?.includes('shades');
  return (
    <svg viewBox="0 0 64 64" width="100%" height="100%" aria-hidden="true">
      <rect width="64" height="64" fill={color} />
      <circle cx="46" cy="14" r="20" fill="#fff" opacity=".18" />
      <HairBack l={l} />
      {/* shoulders and neck */}
      <path d="M12 64c1-9 7-14 14-15h12c7 1 13 6 14 15z" fill={l.shirt} />
      <path d="M27 49l5 5 5-5" fill="none" stroke="rgba(0,0,0,.18)" strokeWidth="1.4" />
      <path d="M27.5 41h9v8c-1.5 1.6-3 2.4-4.5 2.4s-3-.8-4.5-2.4z" fill={l.skin} />
      <path d="M27.5 44c3 1.4 6 1.4 9 0" stroke="rgba(0,0,0,.12)" strokeWidth="2" />
      {/* head */}
      <ellipse cx="19.6" cy="31" rx="2.6" ry="3.4" fill={l.skin} />
      <ellipse cx="44.4" cy="31" rx="2.6" ry="3.4" fill={l.skin} />
      <ellipse cx="32" cy="29.5" rx="12.6" ry="14.2" fill={l.skin} />
      <ellipse cx="25" cy="35" rx="2.4" ry="1.5" fill="#e76f51" opacity=".18" />
      <ellipse cx="39" cy="35" rx="2.4" ry="1.5" fill="#e76f51" opacity=".18" />
      {!hidesEyes && (
        <g>
          <path d="M23.8 26.2c1.6-1 3.4-1 5 0M35.2 26.2c1.6-1 3.4-1 5 0" stroke={l.hair === '#d9d4cc' ? '#8a8378' : '#2b1d14'} strokeWidth="1.2" strokeLinecap="round" fill="none" />
          <ellipse cx="26.5" cy="30.4" rx="1.5" ry="1.8" fill="#1d1410" />
          <ellipse cx="37.5" cy="30.4" rx="1.5" ry="1.8" fill="#1d1410" />
          <circle cx="27" cy="29.8" r=".5" fill="#fff" />
          <circle cx="38" cy="29.8" r=".5" fill="#fff" />
        </g>
      )}
      <path d="M32 31.5c-.6 1.6-1.2 2.6-1.6 3.2.5.4 1.6.5 2.6.2" stroke="rgba(0,0,0,.22)" strokeWidth="1" fill="none" strokeLinecap="round" />
      <path d="M28.6 39c2.1 1.6 4.7 1.6 6.8 0" stroke="#7a2e22" strokeWidth="1.3" fill="none" strokeLinecap="round" />
      <HairFront l={l} />
      <Extras l={l} />
    </svg>
  );
});

interface Props {
  avatar?: AvatarT;
  name: string;
  size?: number;
  ring?: string;
}

export const Avatar = memo(function Avatar({ avatar, name, size = 48, ring = 'transparent' }: Props) {
  const style = {
    width: size,
    height: size,
    borderRadius: '50%',
    overflow: 'hidden',
    boxShadow: `0 0 0 3px ${ring}`,
    flex: 'none',
    background: '#333',
    display: 'inline-flex',
  } as const;

  if (avatar?.kind !== 'character' && avatar?.url) {
    return <img src={mediaUrl(avatar.url)} alt="" width={size} height={size} style={{ ...style, objectFit: 'cover' }} referrerPolicy="no-referrer" loading="lazy" />;
  }

  return (
    <span style={style} role="img" aria-label={name}>
      <Character id={avatar?.character ?? 'c01'} color={avatar?.color ?? AVATAR_COLORS[0]!} />
    </span>
  );
});
