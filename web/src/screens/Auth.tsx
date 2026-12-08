import { useEffect, useRef, useState, type FormEvent } from 'react';
import { Hero } from '../components/Hero';
import { api } from '../lib/api';
import { inAppBrowser } from '../lib/invite';
import { setState } from '../lib/store';

declare global {
  interface Window {
    google?: {
      accounts: {
        id: {
          initialize: (o: { client_id: string; callback: (r: { credential: string }) => void }) => void;
          renderButton: (el: HTMLElement, o: Record<string, unknown>) => void;
        };
      };
    };
  }
}

function loadGoogle(): Promise<void> {
  if (window.google) return Promise.resolve();
  return new Promise((resolve, reject) => {
    const s = document.createElement('script');
    s.src = 'https://accounts.google.com/gsi/client';
    s.async = true;
    s.onload = () => resolve();
    s.onerror = () => reject(new Error('Could not load Google sign-in'));
    document.head.appendChild(s);
  });
}

const FEATURES = [
  { icon: '♠', title: '3 games', sub: 'Classic · AK47 · Muflis' },
  { icon: '₹', title: 'Bank', sub: 'Loans & settle-up' },
  { icon: '◉', title: 'Live', sub: 'Chat & mic' },
];

export function Auth() {
  const [mode, setMode] = useState<'login' | 'signup'>('login');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPw, setShowPw] = useState(false);
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [errs, setErrs] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const googleRef = useRef<HTMLDivElement>(null);
  const [googleOn, setGoogleOn] = useState(false);

  useEffect(() => {
    let alive = true;
    api
      .config()
      .then(async (c) => {
        if (!c.googleClientId || !alive) return;
        await loadGoogle();
        if (!alive || !googleRef.current || !window.google) return;
        window.google.accounts.id.initialize({
          client_id: c.googleClientId,
          callback: (r) =>
            api
              .google(r.credential)
              .then((user) => setState({ user }))
              .catch((e: Error) => setError(e.message)),
        });
        window.google.accounts.id.renderButton(googleRef.current, { theme: 'outline', size: 'large', width: 300, text: 'continue_with', shape: 'pill' });
        setGoogleOn(true);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const bad: Record<string, string> = {};
    if (mode === 'signup' && !name.trim()) bad.name = 'Enter your name';
    if (!email.trim()) bad.email = 'Enter your email';
    else if (!/^\S+@\S+\.\S+$/.test(email.trim())) bad.email = 'Enter a valid email';
    if (!password) bad.password = 'Enter your password';
    else if (mode === 'signup' && password.length < 8) bad.password = 'Use at least 8 characters';
    setErrs(bad);
    if (Object.keys(bad).length) return;
    setBusy(true);
    setError('');
    try {
      const user = mode === 'login' ? await api.login(email, password) : await api.signup(email, password, name);
      setState({ user });
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };


  return (
    <div className="start">
      <Hero cards>
        <div className="kicker hero-kicker">Home game with friends</div>
        <h1 className="display hero-title">Teen Patti</h1>
        <p className="hero-lead">Deal, bluff and settle up with friends.</p>
        <ul className="hero-feats">
          {FEATURES.map((f) => (
            <li key={f.title}><span className="hero-feat-ic" aria-hidden="true">{f.icon}</span><b>{f.title}</b><small>{f.sub}</small></li>
          ))}
        </ul>
      </Hero>

      <form className="start-card" onSubmit={submit} noValidate>
        <div className="seg" style={{ gridTemplateColumns: '1fr 1fr' }} role="group" aria-label="Sign in or create account">
          <button type="button" aria-pressed={mode === 'login'} onClick={() => { setMode('login'); setError(''); setErrs({}); }}>Sign in</button>
          <button type="button" aria-pressed={mode === 'signup'} onClick={() => { setMode('signup'); setError(''); setErrs({}); }}>Create account</button>
        </div>

        {inAppBrowser && googleOn && (
          <div className="inapp-note" role="note">Google sign-in doesn’t work inside this app’s browser. Tap ⋯ and choose <b>Open in browser</b>, or sign in with email below.</div>
        )}
        <div ref={googleRef} className="google-slot" style={{ minHeight: googleOn ? 44 : 0 }} />
        {googleOn && <div className="divider"><span>or with email</span></div>}

        {mode === 'signup' && (
          <label className="field">
            <span>Name <span className="req" aria-hidden="true">*</span></span>
            <input className={`input${errs.name ? ' input-bad' : ''}`} value={name} onChange={(e) => { setName(e.target.value); setErrs((x) => ({ ...x, name: '' })); }}
              autoComplete="given-name" maxLength={24} aria-required="true" aria-invalid={!!errs.name} />
            {errs.name && <span className="field-err">{errs.name}</span>}
          </label>
        )}
        <label className="field">
          <span>Email <span className="req" aria-hidden="true">*</span></span>
          <input className={`input${errs.email ? ' input-bad' : ''}`} type="email" value={email} onChange={(e) => { setEmail(e.target.value); setErrs((x) => ({ ...x, email: '' })); }}
            autoComplete="email" aria-required="true" aria-invalid={!!errs.email} />
          {errs.email && <span className="field-err">{errs.email}</span>}
        </label>
        <label className="field">
          <span>Password <span className="req" aria-hidden="true">*</span></span>
          <span className="pw">
            <input className={`input${errs.password ? ' input-bad' : ''}`} type={showPw ? 'text' : 'password'} value={password}
              onChange={(e) => { setPassword(e.target.value); setErrs((x) => ({ ...x, password: '' })); }}
              autoComplete={mode === 'login' ? 'current-password' : 'new-password'} aria-required="true" aria-invalid={!!errs.password} />
            <button type="button" className="pw-eye" onClick={() => setShowPw((v) => !v)} aria-label={showPw ? 'Hide password' : 'Show password'} aria-pressed={showPw}>
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z" /><circle cx="12" cy="12" r="3" />
                {showPw && <path d="M3 3l18 18" />}
              </svg>
            </button>
          </span>
          {errs.password && <span className="field-err">{errs.password}</span>}
        </label>

        {error && <div className="error" role="alert">{error}</div>}

        <button className="btn btn-dark" disabled={busy} style={{ minHeight: 54, fontSize: 17 }}>
          {busy ? 'Please wait…' : mode === 'login' ? 'Sign in' : 'Create account'}
        </button>
      </form>
    </div>
  );
}
