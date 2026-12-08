package room

import (
	"testing"
	"time"

	"teenpatti/internal/engine"
)

func withBots(t *testing.T, n int) (*Room, *Session, *fakeConn) {
	t.Helper()

	m := NewManager(nil, nopLog{})
	c := &fakeConn{}

	s, err := m.Create(c, "Bot game", User{ID: "nipun", Name: "Nipun"})
	if err != nil {
		t.Fatal(err)
	}

	for range n {
		do(t, s.Room, "nipun", In{T: "addBot"})
	}

	return s.Room, s, c
}

// humanStep makes the human pay boots and pack on their turn; it reports the round number.
func humanStep(r *Room) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Round != nil {
		lg := r.Round.Legal("nipun")
		switch {
		case lg.BootDue > 0:
			_ = r.applyAction(engine.Action{Type: engine.ActBoot, Player: "nipun", Pay: true})
		case lg.MyTurn:
			_ = r.applyAction(engine.Action{Type: engine.ActPack, Player: "nipun"})
		}
	}

	return r.RoundNo
}

func TestBotsPlayRoundsAndCoinsAddUp(t *testing.T) {
	r, _, _ := withBots(t, 3)

	v := view(r, "nipun")
	if len(v.Members) != 4 || !v.Members[1].Bot || !v.Members[1].Connected || len(v.Homes) != 1 {
		t.Fatalf("members %+v homes %+v", v.Members, v.Homes)
	}

	do(t, r, "nipun", In{T: "start"})

	deadline := time.Now().Add(20 * time.Second)
	for humanStep(r) < 12 {
		if time.Now().After(deadline) {
			t.Fatalf("stuck at round %d phase %s", r.RoundNo, r.Round.Phase)
		}

		time.Sleep(time.Millisecond)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	net := 0
	for _, m := range r.Members {
		net += r.standing(m).Net()
	}

	if net != 0 {
		t.Fatalf("nets sum to %d", net)
	}

	for _, l := range r.viewFor("nipun").Loans {
		if r.member(l.From).Bot {
			t.Fatalf("bot loan left for the admin: %+v", l)
		}
	}
}

func TestBotAdminRules(t *testing.T) {
	r, _, _ := withBots(t, 1)

	if err := r.Handle("nipun", In{T: "removeBot", To: "nipun"}); err == nil {
		t.Fatal("removed a human as a bot")
	}

	bot := view(r, "nipun").Members[1].ID
	do(t, r, "nipun", In{T: "removeBot", To: bot})

	if n := len(view(r, "nipun").Members); n != 1 {
		t.Fatalf("lobby removal left %d members", n)
	}

	for range 6 {
		do(t, r, "nipun", In{T: "addBot"})
	}

	if err := r.Handle("nipun", In{T: "addBot"}); err == nil {
		t.Fatal("room went over 7 players")
	}

	// After a round, removing only benches the bot so its coins stay in the settlement.
	r.mu.Lock()
	r.RoundNo = 1
	bot = r.Members[1].ID
	r.mu.Unlock()
	do(t, r, "nipun", In{T: "removeBot", To: bot})

	v := view(r, "nipun")
	if len(v.Members) != 7 || !v.Members[1].SittingOut {
		t.Fatalf("bot should sit out, got %+v", v.Members[1])
	}
}

func TestOnlyAdminAddsBots(t *testing.T) {
	r, _ := setup(t, nil, "ram", "ankit")

	if err := r.Handle("ankit", In{T: "addBot"}); err == nil {
		t.Fatal("non-admin added a bot")
	}
}

func TestBotsStopWithoutHumans(t *testing.T) {
	r, s, c := withBots(t, 2)
	do(t, r, "nipun", In{T: "start"})

	// Pay the boot and pack on the first turn, then leave.
	waitFor(t, func() bool {
		humanStep(r)
		r.mu.Lock()
		defer r.mu.Unlock()

		for _, p := range r.Round.Players {
			if p.ID == "nipun" && p.Status == engine.StatusPacked {
				return true
			}
		}

		return r.Round.Phase == engine.PhaseEnded
	})
	s.Leave(c)

	waitFor(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()

		return r.Status == StatusPaused
	})

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.RoundNo > 2 {
		t.Fatalf("bots kept playing alone: round %d", r.RoundNo)
	}
}

func TestBotAnswersFriendLoan(t *testing.T) {
	r, _, _ := withBots(t, 1)
	bot := view(r, "nipun").Members[1].ID
	do(t, r, "nipun", In{T: "borrow", Lender: bot, Amount: 10})

	waitFor(t, func() bool { return len(view(r, "nipun").Debts) == 1 })
}

func TestStrength(t *testing.T) {
	r := &Room{Round: &engine.Round{Variant: engine.Classic, Players: []*engine.Player{
		{ID: "top", Cards: engine.MustHand("As Ah Ad")},
		{ID: "low", Cards: engine.MustHand("2s 3h 5d")},
	}}}

	if s := r.estimate("top"); s < 0.99 {
		t.Fatalf("AAA strength %.2f", s)
	}

	if s := r.estimate("low"); s > 0.05 {
		t.Fatalf("2-3-5 strength %.2f", s)
	}

	r.Round.Variant = engine.Muflis
	if s := r.estimate("low"); s < 0.95 {
		t.Fatalf("2-3-5 in Muflis %.2f", s)
	}
}

func BenchmarkStrength(b *testing.B) {
	r := &Room{Round: &engine.Round{Variant: engine.AK47, Players: []*engine.Player{{ID: "x", Cards: engine.MustHand("Qs Jh 9d")}}}}

	for b.Loop() {
		r.estimate("x")
	}
}
