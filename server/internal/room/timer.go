package room

import (
	"fmt"
	"time"

	"teenpatti/internal/engine"
)

// armTimer sets the one pending deadline: boot decisions, the current turn, a side-show reply, or the next round.
func (r *Room) armTimer() {
	defer r.armBot()

	if r.timer != nil {
		r.timer.Stop()
	}

	r.timer, r.timerKey, r.deadline = nil, "", time.Time{}

	if r.Round == nil || r.Status == StatusEnded {
		return
	}

	rd := r.Round
	key := fmt.Sprintf("%d|%s|%d|%d", r.RoundNo, rd.Phase, rd.Turn, rd.Pot)

	var wait time.Duration

	switch rd.Phase {
	case engine.PhaseEnded:
		if r.Status != StatusPlaying && !r.EndAfterRound {
			return
		}

		wait = NextRoundDelay
	case engine.PhaseBoot:
		wait = time.Duration(BootSeconds) * time.Second
	default:
		if r.Config.TurnSeconds == 0 {
			return
		}

		wait = time.Duration(r.Config.TurnSeconds) * time.Second
	}

	if rd.SideShow != nil {
		key += "|" + rd.SideShow.From
	}

	r.timerKey = key
	if rd.Phase != engine.PhaseEnded {
		r.deadline = time.Now().Add(wait)
	}

	r.timer = time.AfterFunc(wait, func() { r.expire(key) })
}

func (r *Room) expire(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if key != r.timerKey || r.Round == nil {
		return
	}

	rd := r.Round

	switch rd.Phase {
	case engine.PhaseEnded:
		if err := r.newRound(); err != nil {
			r.log.Errorf("room %s: next round failed: %v", r.Code, err)
		}
	case engine.PhaseBoot:
		for _, p := range rd.Players {
			if p.Status == engine.StatusWaiting {
				_ = r.applyAction(engine.Action{Type: engine.ActBoot, Player: p.ID, Pay: false})
			}
		}
	case engine.PhaseSideShow:
		_ = r.applyAction(engine.Action{Type: engine.ActSideShowReply, Player: rd.SideShow.To, Accept: false})
	case engine.PhaseBetting:
		id := rd.Players[rd.Turn].ID
		r.system(r.name(id) + " ran out of time")
		_ = r.applyAction(engine.Action{Type: engine.ActPack, Player: id})
	}

	r.broadcast()
}
