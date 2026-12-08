import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { api, getToken, setToken } from './lib/api';
import { connect, disconnect, leaveGame, leaveRoom } from './lib/socket';
import { setState, toast, useApp } from './lib/store';
import { Auth } from './screens/Auth';
import { Home } from './screens/Home';

// The table and profile load on demand so the sign-in screen stays tiny.
const Table = lazy(() => import('./screens/Table').then((m) => ({ default: m.Table })));
const Lobby = lazy(() => import('./screens/Lobby').then((m) => ({ default: m.Lobby })));
const Waiting = lazy(() => import('./screens/Waiting').then((m) => ({ default: m.Waiting })));
const GameOver = lazy(() => import('./screens/GameOver').then((m) => ({ default: m.GameOver })));
const Profile = lazy(() => import('./screens/Profile').then((m) => ({ default: m.Profile })));

export function App() {
  const user = useApp((s) => s.user);
  const userId = user?.id;
  const status = useApp((s) => s.room?.status);
  // Joined (or sitting out) mid-round: wait in the waiting room until the next boot.
  const waiting = useApp((s) => {
    const rd = s.room?.round;
    return s.room?.status !== 'lobby' && !!rd && rd.phase !== 'ended' && !rd.players.some((p) => p.id === s.you);
  });
  const connected = useApp((s) => s.connected);
  const toastMsg = useApp((s) => s.toast);
  const [booting, setBooting] = useState(!!getToken());
  const [showProfile, setShowProfile] = useState(false);
  const [confirmLeave, setConfirmLeave] = useState(false);
  const isAdmin = useApp((s) => !!s.room && s.room.adminId === s.you);
  const emptyEnd = useApp((s) => s.room?.status === 'ended' && s.room.roundNo === 0);

  // A game that ended before any round has nothing to show: straight home.
  useEffect(() => {
    if (!emptyEnd) return;
    leaveRoom();
    toast('Game ended');
  }, [emptyEnd]);

  // Phone Back: closes the profile, leaves Game over, and asks before walking out of a live game.
  const backTo = showProfile ? 'profile' : status ? 'game' : '';
  const onBack = useRef(() => {});
  onBack.current = () => {
    if (backTo === 'profile') setShowProfile(false);
    else if (status === 'ended') leaveRoom();
    else {
      history.pushState({ tp: 1 }, '');
      setConfirmLeave(true);
    }
  };
  useEffect(() => {
    if (!backTo) return;
    history.pushState({ tp: 1 }, '');
    const pop = () => onBack.current();
    addEventListener('popstate', pop);
    return () => {
      removeEventListener('popstate', pop);
      if (history.state?.tp) history.back();
    };
  }, [backTo]);
  useEffect(() => {
    if (!status || status === 'ended') setConfirmLeave(false);
  }, [status]);

  useEffect(() => {
    if (!getToken()) return;
    api
      .me()
      .then((u) => setState({ user: u }))
      .catch(() => setToken(''))
      .finally(() => setBooting(false));
  }, []);

  useEffect(() => {
    if (!userId) return;
    connect();
    return () => disconnect();
  }, [userId]);

  const signOut = () => {
    setToken('');
    localStorage.removeItem('tp.room');
    setState({ user: null, room: null, chat: [] });
  };

  let screen;
  if (booting) screen = <div className="page muted">Loading…</div>;
  else if (!user) screen = <Auth />;
  else if (showProfile) screen = <Profile onBack={() => setShowProfile(false)} onSignOut={signOut} />;
  else if (!status) screen = <Home onProfile={() => setShowProfile(true)} />;
  else if (status === 'ended') screen = <GameOver />;
  else if (status === 'lobby') screen = <Lobby />;
  else if (waiting) screen = <Waiting />;
  else screen = <Table />;

  return (
    <div className="app">
      {user && !connected && <div className="offline" role="status">Reconnecting…</div>}
      <Suspense fallback={<div className="page muted">Loading…</div>}>{screen}</Suspense>
      {confirmLeave && (
        <div className="scrim scrim-top" onClick={() => setConfirmLeave(false)}>
          <div className="sheet" onClick={(e) => e.stopPropagation()} role="dialog" aria-label={isAdmin ? 'End game' : 'Leave game'}>
            <h2 className="display">{isAdmin ? 'End the game?' : 'Leave the game?'}</h2>
            <p className="muted" style={{ margin: 0 }}>{isAdmin ? 'You are the Admin, so this ends the game for everyone. A round in play is finished first.' : 'Your coins stay on the books, and you can rejoin with the code.'}</p>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
              <button className="btn" onClick={() => setConfirmLeave(false)}>Stay</button>
              <button className="btn btn-danger" onClick={() => { setConfirmLeave(false); leaveGame(); }}>{isAdmin ? 'End game' : 'Leave'}</button>
            </div>
          </div>
        </div>
      )}
      {toastMsg && <div className="toast" role="status">{toastMsg}</div>}
    </div>
  );
}
