package room

import (
	"testing"
	"time"
)

func sumNets(v *View) int {
	t := 0
	for _, m := range v.Members {
		t += m.Net
	}

	return t
}

func TestPlayerLeavesMidRoundAndCanComeBack(t *testing.T) {
	m := NewManager(nil, nopLog{})
	s, _ := m.Create(&fakeConn{}, "Game", User{ID: "ram", Name: "Ram"})
	r := s.Room

	for _, id := range []string{"ankit", "kiran"} {
		if _, err := m.Join(&fakeConn{}, r.Code, User{ID: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}

	do(t, r, "ram", In{T: "start"})

	for _, id := range []string{"ram", "ankit", "kiran"} {
		do(t, r, id, In{T: "act", Act: "boot", Pay: true})
	}

	do(t, r, "ankit", In{T: "leave"})

	v := view(r, "ram")
	if v.Status == StatusEnded || !v.Members[1].Left || !v.Members[1].SittingOut {
		t.Fatalf("a player leaving must not end the game: status %s member %+v", v.Status, v.Members[1])
	}

	for _, p := range v.Round.Players {
		if p.ID == "ankit" && p.Status != "packed" {
			t.Fatalf("leaver should be packed, got %s", p.Status)
		}
	}

	if n := sumNets(v); n != 0 {
		t.Fatalf("nets sum to %d", n)
	}

	if _, err := m.Join(&fakeConn{}, r.Code, User{ID: "ankit", Name: "ankit"}); err != nil {
		t.Fatal(err)
	}

	if v := view(r, "ram"); v.Members[1].Left || v.Members[1].SittingOut {
		t.Fatalf("rejoining should bring the player back: %+v", v.Members[1])
	}
}

func TestAdminLeavingBetweenRoundsEndsGame(t *testing.T) {
	m := NewManager(nil, nopLog{})
	s, _ := m.Create(&fakeConn{}, "Game", User{ID: "ram", Name: "Ram"})
	r := s.Room
	_, _ = m.Join(&fakeConn{}, r.Code, User{ID: "ankit", Name: "Ankit"})

	do(t, r, "ram", In{T: "leave"})

	if v := view(r, "ankit"); v.Status != StatusEnded {
		t.Fatalf("status %s, want ended", v.Status)
	}

	if err := r.Handle("ankit", In{T: "start"}); err == nil {
		t.Fatal("an ended game must refuse actions")
	}

	if _, err := m.Join(&fakeConn{}, r.Code, User{ID: "kiran", Name: "Kiran"}); err == nil {
		t.Fatal("nobody new can join an ended game")
	}

	if _, err := m.Join(&fakeConn{}, r.Code, User{ID: "ankit", Name: "Ankit"}); err != nil {
		t.Fatalf("players can still open the results: %v", err)
	}
}

func TestEndGameWaitsForTheRound(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit", "kiran")
	do(t, r, "ram", In{T: "start"})
	bootAll(t, r, ps)

	if err := r.Handle("ankit", In{T: "end"}); err == nil {
		t.Fatal("only the admin ends the game")
	}

	do(t, r, "ram", In{T: "end"})

	if v := view(r, "ram"); v.Status == StatusEnded {
		t.Fatal("the running round must finish first")
	}

	// Two players pack; the round ends and so does the game.
	for range 2 {
		do(t, r, view(r, "ram").Round.Turn, In{T: "act", Act: "pack"})
	}

	waitFor(t, func() bool { return view(r, "ram").Status == StatusEnded })

	v := view(r, "ram")
	if v.RoundNo != 1 || sumNets(v) != 0 {
		t.Fatalf("round %d nets %d: no new round and coins add up", v.RoundNo, sumNets(v))
	}
}

func TestIdleRoomEndsAndIsDropped(t *testing.T) {
	m := NewManager(nil, nopLog{})
	c := &fakeConn{}
	s, _ := m.Create(c, "Game", User{ID: "ram", Name: "Ram"})
	r := s.Room

	now := time.Now()
	m.sweep(now)

	if view(r, "ram").Status == StatusEnded {
		t.Fatal("a connected player keeps the game open")
	}

	s.Leave(c)
	m.sweep(now)                  // starts the idle clock
	m.sweep(now.Add(IdleEnd / 2)) // not yet
	if view(r, "ram").Status == StatusEnded {
		t.Fatal("ended too early")
	}

	m.sweep(now.Add(IdleEnd))
	if view(r, "ram").Status != StatusEnded {
		t.Fatal("an empty room should end after IdleEnd")
	}

	m.sweep(now.Add(IdleEnd + time.Minute))
	if _, err := m.get(r.Code); err == nil {
		t.Fatal("an ended, empty room should leave memory")
	}
}

func TestOnlyRealCoinValues(t *testing.T) {
	ok := DefaultConfig()
	ok.Denoms = []Denom{{1, 10}, {5, 4}, {20, 2}, {100, 1}}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}

	for _, d := range [][]Denom{{{25, 1}}, {{5, 1}, {5, 2}}, {{10, 100}}} {
		bad := DefaultConfig()
		bad.Denoms = d
		if bad.Validate() == nil {
			t.Fatalf("%v should be refused", d)
		}
	}
}
