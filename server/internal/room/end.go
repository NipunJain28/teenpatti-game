package room

import (
	"context"
	"time"

	"teenpatti/internal/engine"
)

// IdleEnd is how long a room may sit with no player connected before the game ends by itself.
var IdleEnd = 15 * time.Minute

// end is the admin's "End game": now if no round is being played, otherwise once it finishes.
func (r *Room) end(m *Member) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	if r.Round != nil && r.Round.Phase != engine.PhaseEnded {
		r.EndAfterRound = true
		r.system("The game ends after this round")

		return nil
	}

	r.finish("The admin ended the game")

	return nil
}

// finish closes the game for good: no more rounds, loans or joins; the results stay readable.
func (r *Room) finish(why string) {
	if r.Status == StatusEnded {
		return
	}

	r.Status, r.EndedAt, r.EndAfterRound = StatusEnded, time.Now(), false

	if r.timer != nil {
		r.timer.Stop()
	}

	r.timer, r.timerKey, r.deadline = nil, "", time.Time{}

	if r.botTimer != nil {
		r.botTimer.Stop()
		r.botTimer = nil
	}

	r.botSeq++

	for _, l := range r.Loans {
		if l.Status == "pending" {
			l.Status = "rejected"
		}
	}

	r.system(why + ". Final results are in.")
}

func (r *Room) humanConnected() bool {
	for _, m := range r.Members {
		if !m.Bot && m.connected > 0 {
			return true
		}
	}

	return false
}

// sweep ends rooms nobody has been in for IdleEnd and drops ended, empty rooms from memory.
func (m *Manager) sweep(now time.Time) {
	m.mu.Lock()
	rooms := make([]*Room, 0, len(m.rooms))

	for _, r := range m.rooms {
		rooms = append(rooms, r)
	}
	m.mu.Unlock()

	var drop, live []string

	for _, r := range rooms {
		r.mu.Lock()

		switch {
		case r.humanConnected():
			r.emptySince = time.Time{}
		case r.Status == StatusEnded:
			drop = append(drop, r.Code) // ended at least one sweep ago, so its final state is saved
		case r.emptySince.IsZero():
			r.emptySince = now
		case now.Sub(r.emptySince) >= IdleEnd:
			r.finish("Everyone left")
			r.broadcast()
		}

		if r.Status != StatusEnded {
			live = append(live, r.Code)
		}

		r.mu.Unlock()
	}

	m.mu.Lock()
	for _, code := range drop {
		delete(m.rooms, code)
	}
	m.mu.Unlock()

	// Rooms left over from a restart aren't in memory; end them in the database, hourly so idle minutes cost no queries.
	if m.store != nil && now.Sub(m.dbSweptAt) >= time.Hour {
		m.dbSweptAt = now

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := m.store.EndIdleRooms(ctx, now.Add(-IdleEnd), live); err != nil {
			m.log.Errorf("ending idle rooms: %v", err)
		}
	}
}

// Sweep runs the idle check every minute until ctx is done.
func (m *Manager) Sweep(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			m.sweep(now)
		}
	}
}

// leaveGame takes a player out for good (their coins stay on the books); the admin leaving ends the game.
func (r *Room) leaveGame(m *Member) error {
	r.foldOut(m)

	if m.ID == r.AdminID {
		if r.Round != nil && r.Round.Phase != engine.PhaseEnded {
			r.EndAfterRound = true
			r.system(m.Name + " (Admin) left. The game ends after this round")

			return nil
		}

		r.finish(m.Name + " (Admin) left")

		return nil
	}

	m.Left, m.SittingOut = true, true
	r.system(m.Name + " left the game")

	return nil
}

// foldOut skips the boot or packs, so a leaving player never holds up the round.
func (r *Room) foldOut(m *Member) {
	rd := r.Round
	if rd == nil || rd.Phase == engine.PhaseEnded {
		return
	}

	for _, p := range rd.Players {
		if p.ID != m.ID {
			continue
		}

		switch {
		case rd.Phase == engine.PhaseBoot && p.Status == engine.StatusWaiting:
			_ = r.applyAction(engine.Action{Type: engine.ActBoot, Player: p.ID, Pay: false})
		case p.Status == engine.StatusActive:
			_ = r.applyAction(engine.Action{Type: engine.ActPack, Player: p.ID})
		}
	}
}
