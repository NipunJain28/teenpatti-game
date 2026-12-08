export interface Theme {
  bg: string;
  felt: string;
  rail: string;
  accent: string;
  /** CSS background for the room behind the table. */
  scene: string;
}

// Five home looks; each home in a room picks one.
export const THEMES: Record<string, Theme> = {
  'Living Room': {
    bg: '#24150e', felt: '#7a2e1f', rail: '#8b5a2b', accent: '#f2b84b',
    scene: 'radial-gradient(circle at 20% 10%, rgba(255,190,110,.18), transparent 45%), #24150e',
  },
  'Rooftop Terrace': {
    bg: '#0f1630', felt: '#1f4e5f', rail: '#b8925a', accent: '#ffd36e',
    scene: 'radial-gradient(circle at 80% 0%, rgba(160,180,255,.18), transparent 40%), radial-gradient(1px 1px at 20% 15%, #fff8, transparent), radial-gradient(1px 1px at 60% 8%, #fff8, transparent), #0f1630',
  },
  Farmhouse: {
    bg: '#17241a', felt: '#2f6b3a', rail: '#6b4a2b', accent: '#f4c27a',
    scene: 'radial-gradient(circle at 50% 0%, rgba(255,220,140,.14), transparent 50%), #17241a',
  },
  'Diwali Night': {
    bg: '#260d26', felt: '#6a1b4d', rail: '#c9961a', accent: '#ffb703',
    scene: 'radial-gradient(circle at 15% 85%, rgba(255,170,0,.22), transparent 30%), radial-gradient(circle at 85% 85%, rgba(255,170,0,.22), transparent 30%), #260d26',
  },
  'Classic Casino': {
    bg: '#0a1a13', felt: '#0f5132', rail: '#3b2a1a', accent: '#e9c46a',
    scene: 'radial-gradient(circle at 50% 30%, rgba(255,255,255,.06), transparent 60%), #0a1a13',
  },
};

export const THEME_NAMES = Object.keys(THEMES);
export const theme = (name: string) => THEMES[name] ?? THEMES['Rooftop Terrace']!;
