package room

import (
	"context"
	"sync"
	"testing"
	"time"

	"teenpatti/internal/engine"
)

type fakeConn struct {
	mu  sync.Mutex
	out []Out
}

func (c *fakeConn) Send(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.out = append(c.out, v.(Out))

	return nil
}

func (c *fakeConn) lastState() *View {
	c.mu.Lock()
	defer c.mu.Unlock()

	for i := len(c.out) - 1; i >= 0; i-- {
		if c.out[i].T == "state" {
			return c.out[i].Room
		}
	}

	return nil
}

type nopLog struct{}

func (nopLog) Errorf(string, ...any) {}

// slowStore takes 50ms per call, like a remote database, and counts calls.
type slowStore struct {
	mu     sync.Mutex
	calls  int
	rooms  map[string]string
	ledger []LedgerEntry
	chat   []ChatRow
}

func (s *slowStore) hit() {
	time.Sleep(50 * time.Millisecond)
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
}

func (s *slowStore) EndIdleRooms(context.Context, time.Time, []string) error { return nil }

func (s *slowStore) SaveRoom(_ context.Context, snap Snapshot) error {
	s.hit()
	s.mu.Lock()
	s.rooms[snap.Code] = snap.JSON
	s.mu.Unlock()

	return nil
}

func (s *slowStore) LoadRoom(_ context.Context, code string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if j, ok := s.rooms[code]; ok {
		return j, nil
	}

	return "", ErrNotFound
}
func (s *slowStore) AddLedger(_ context.Context, e []LedgerEntry) error {
	s.hit()
	s.mu.Lock()
	s.ledger = append(s.ledger, e...)
	s.mu.Unlock()

	return nil
}
func (s *slowStore) AddChat(_ context.Context, rows []ChatRow) error {
	s.hit()
	s.mu.Lock()
	s.chat = append(s.chat, rows...)
	s.mu.Unlock()

	return nil
}

type player struct {
	id   string
	conn *fakeConn
}

func setup(t testing.TB, store Store, names ...string) (*Room, []player) {
	t.Helper()

	m := NewManager(store, nopLog{})
	ps := make([]player, len(names))
	ps[0].conn, ps[0].id = &fakeConn{}, names[0]

	s, err := m.Create(ps[0].conn, "Test game", User{ID: names[0], Name: names[0]})
	if err != nil {
		t.Fatal(err)
	}

	for i := 1; i < len(names); i++ {
		ps[i].conn, ps[i].id = &fakeConn{}, names[i]
		if _, err := m.Join(ps[i].conn, s.Room.Code, User{ID: names[i], Name: names[i]}); err != nil {
			t.Fatal(err)
		}
	}

	return s.Room, ps
}

func do(t testing.TB, r *Room, id string, in In) {
	t.Helper()

	if err := r.Handle(id, in); err != nil {
		t.Fatalf("%s %+v: %v", id, in, err)
	}
}

func bootAll(t testing.TB, r *Room, ps []player) {
	t.Helper()

	for _, p := range ps {
		do(t, r, p.id, In{T: "act", Act: "boot", Pay: true})
	}
}

func TestHomesFromFirstNames(t *testing.T) {
	r, _ := setup(t, nil, "Ram Kumar", "Ankit")
	v := view(r, "Ram Kumar")

	if len(v.Homes) != 2 || v.Homes[0].Name != "Ram's Home" || v.Homes[1].Name != "Ankit's Home" || v.Home != "Ram's Home" {
		t.Fatalf("homes %+v home %s", v.Homes, v.Home)
	}

	if err := r.Handle("Ankit", In{T: "chooseHome", Home: "Ankit's Home"}); err == nil {
		t.Fatal("only the admin picks the home")
	}

	do(t, r, "Ram Kumar", In{T: "chooseHome", Home: "Ankit's Home", Theme: "Diwali Night"})

	if v := view(r, "Ankit"); v.Home != "Ankit's Home" || v.Theme != "Diwali Night" {
		t.Fatalf("home %s theme %s", v.Home, v.Theme)
	}
}

func TestMain(m *testing.M) {
	NextRoundDelay = 10 * time.Millisecond
	BotThink = time.Millisecond
	m.Run()
}

func TestRoundPrivacyAndDealerRotation(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit", "kiran")
	do(t, r, "ram", In{T: "start"})

	first := view(r, "ram").DealerID
	bootAll(t, r, ps)
	do(t, r, "ankit", In{T: "act", Act: "see"})

	for _, p := range ps {
		v := p.conn.lastState()
		for _, pv := range v.Round.Players {
			if pv.Cards != nil && !(pv.ID == "ankit" && p.id == "ankit") {
				t.Fatalf("%s can see %s's cards", p.id, pv.ID)
			}
		}
	}

	// Everyone but one packs; the next round starts with the next dealer.
	turn := view(r, "ram").Round.Turn
	for _, p := range ps {
		if p.id != turn && view(r, p.id).Round.Phase == engine.PhaseBetting {
			do(t, r, p.id, In{T: "act", Act: "pack"})
		}
	}

	waitFor(t, func() bool { return view(r, "ram").RoundNo == 2 })

	if second := view(r, "ram").DealerID; second == first {
		t.Fatalf("dealer did not move: %s", second)
	}
}

// view reads a member's view under the room lock, as the server does.
func view(r *Room, id string) *View {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.viewFor(id)
}

func waitFor(t testing.TB, ok func() bool) {
	t.Helper()

	for range 200 {
		if ok() {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatal("timed out")
}

func TestBankLoanNeedsAdminAndLimit(t *testing.T) {
	r, _ := setup(t, nil, "ram", "ankit")

	do(t, r, "ankit", In{T: "loan", Amount: 150})

	v := view(r, "ram")
	if len(v.Loans) != 1 || view(r, "ankit").Members[1].Balance != 85 {
		t.Fatalf("loan should wait for the admin: %+v", v.Loans)
	}

	if err := r.Handle("ankit", In{T: "loanDecision", ReqID: v.Loans[0].ID, Approve: true}); err == nil {
		t.Fatal("only the admin approves Bank loans")
	}

	do(t, r, "ram", In{T: "loanDecision", ReqID: v.Loans[0].ID, Approve: true})

	if m := view(r, "ram").Members[1]; m.Balance != 235 || m.BankLoan != 150 || m.Net != 0 {
		t.Fatalf("after loan: %+v", m)
	}

	if err := r.Handle("ankit", In{T: "loan", Amount: 60}); err == nil {
		t.Fatal("loan over the limit must be refused")
	}
}

func TestAdminOwnBankLoanIsPaidAtOnce(t *testing.T) {
	r, _ := setup(t, nil, "ram", "ankit")

	// A request left waiting by an older build is paid when the admin asks again.
	r.mu.Lock()
	r.Loans = append(r.Loans, &LoanRequest{ID: "old", Kind: "bank", From: "ram", Amount: 50, Status: "pending"})
	r.mu.Unlock()

	do(t, r, "ram", In{T: "loan", Amount: 100})

	if m := view(r, "ram").Members[0]; m.Balance != 135 || m.BankLoan != 50 {
		t.Fatalf("stuck request not paid: %+v", m)
	}

	do(t, r, "ram", In{T: "loan", Amount: 100})

	if v := view(r, "ram"); v.Members[0].Balance != 235 || v.Members[0].BankLoan != 150 || len(v.Loans) != 0 {
		t.Fatalf("admin loan should pay at once: %+v loans %+v", v.Members[0], v.Loans)
	}

	if err := r.Handle("ram", In{T: "loan", Amount: 60}); err == nil {
		t.Fatal("the admin's loans still respect the limit")
	}
}

func TestFriendLoanAndSettlementSumToZero(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit", "kiran")

	do(t, r, "kiran", In{T: "borrow", Lender: "ankit", Amount: 40})

	req := view(r, "ankit").Loans[0]
	if err := r.Handle("ram", In{T: "lendReply", ReqID: req.ID, Approve: true}); err == nil {
		t.Fatal("only the lender can answer")
	}

	do(t, r, "ankit", In{T: "lendReply", ReqID: req.ID, Approve: true})

	v := view(r, "ram")
	if v.Members[1].Balance != 45 || v.Members[2].Balance != 125 || v.Members[2].Net != 0 || v.Members[1].Net != 0 {
		t.Fatalf("friend loan: %+v", v.Members)
	}

	// Play a round so money actually moves, then check nets and settlement.
	do(t, r, "ram", In{T: "start"})
	bootAll(t, r, ps)

	for view(r, "ram").Round.Phase == engine.PhaseBetting {
		turn := view(r, "ram").Round.Turn
		do(t, r, turn, In{T: "act", Act: "pack"})
	}

	v = view(r, "ram")
	sum := 0

	for _, m := range v.Members {
		sum += m.Net
	}

	if sum != 0 {
		t.Fatalf("nets sum to %d", sum)
	}

	paid := map[string]int{}
	for _, p := range v.Settlement {
		paid[p.From] -= p.Amount
		paid[p.To] += p.Amount
	}

	for _, m := range v.Members {
		if paid[m.ID] != m.Net {
			t.Fatalf("%s settles %d but net %d", m.ID, paid[m.ID], m.Net)
		}
	}

	do(t, r, "kiran", In{T: "repay", To: "ankit", Amount: 40})

	if view(r, "ram").Debts != nil {
		t.Fatal("debt should be cleared")
	}
}

func TestOutOfCoinsCanLoanMidTurn(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit")
	do(t, r, "ram", In{T: "config", Config: &Config{Denoms: []Denom{{5, 2}}, Boot: 5, PotLimit: 1000, LoanLimit: 100, AutoApproveLoans: true, VariantMode: "classic", TurnSeconds: 30}})
	do(t, r, "ram", In{T: "start"})
	bootAll(t, r, ps)

	turn := view(r, "ram").Round.Turn
	if err := r.Handle(turn, In{T: "act", Act: "chaal", Raise: true}); err == nil {
		t.Fatal("a 10-coin raise with 5 coins must be refused")
	}

	do(t, r, turn, In{T: "loan", Amount: 50}) // auto-approved
	do(t, r, turn, In{T: "act", Act: "chaal", Raise: true})

	if v := view(r, turn); v.Round.Pot != 20 || v.Round.Stake != 10 {
		t.Fatalf("pot %d stake %d", v.Round.Pot, v.Round.Stake)
	}
}

func TestReconnectKeepsSeat(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit")
	s := &Session{Room: r, Member: "ankit"}
	s.Leave(ps[1].conn)

	if view(r, "ram").Members[1].Connected {
		t.Fatal("ankit should show as away")
	}

	m := NewManager(nil, nopLog{})
	m.rooms[r.Code] = r

	if _, err := m.Join(&fakeConn{}, r.Code, User{ID: "ankit", Name: "Ankit"}); err != nil {
		t.Fatal(err)
	}

	if v := view(r, "ram"); len(v.Members) != 2 || !v.Members[1].Connected {
		t.Fatalf("rejoin should reuse the seat: %+v", v.Members)
	}
}

// The hot path must not wait on the database: a 50ms store may not slow a move.
func TestMovesDoNotWaitForDatabase(t *testing.T) {
	st := &slowStore{rooms: map[string]string{}}
	r, ps := setup(t, st, "ram", "ankit", "kiran", "priya", "sahil", "dev", "nipun")
	do(t, r, "ram", In{T: "start"})

	start := time.Now()
	bootAll(t, r, ps)
	do(t, r, "ram", In{T: "chat", Text: "chal"})

	if d := time.Since(start); d > 20*time.Millisecond {
		t.Fatalf("8 moves took %v with a slow database", d)
	}

	waitFor(t, func() bool { st.mu.Lock(); defer st.mu.Unlock(); return st.rooms[r.Code] != "" })
}

func BenchmarkMove(b *testing.B) {
	st := &slowStore{rooms: map[string]string{}}
	r, ps := setup(b, st, "ram", "ankit", "kiran", "priya", "sahil", "dev", "nipun")
	do(b, r, "ram", In{T: "start"})
	bootAll(b, r, ps)

	b.ResetTimer()

	for range b.N {
		v := view(r, "ram")
		turn := v.Round.Turn
		if err := r.Handle(turn, In{T: "act", Act: "see"}); err != nil {
			_ = err
		}

		r.mu.Lock()
		// Undo "see" so the benchmark repeats the same move without growing the pot.
		for _, p := range r.Round.Players {
			p.Seen = false
		}
		r.mu.Unlock()
	}
}

func TestCreatorBuyInIsRecordedUnderRoomCode(t *testing.T) {
	st := &slowStore{rooms: map[string]string{}}
	r, _ := setup(t, st, "ram")

	waitFor(t, func() bool { st.mu.Lock(); defer st.mu.Unlock(); return len(st.ledger) > 0 })

	st.mu.Lock()
	defer st.mu.Unlock()

	if st.ledger[0].Room != r.Code || st.ledger[0].Kind != "buy_in" {
		t.Fatalf("buy-in row %+v, room %s", st.ledger[0], r.Code)
	}
}

func TestOnlyPeoplesMessagesAreArchived(t *testing.T) {
	st := &slowStore{rooms: map[string]string{}}
	r, _ := setup(t, st, "ram", "ankit")

	do(t, r, "ankit", In{T: "chat", Text: "hello"})
	waitFor(t, func() bool { st.mu.Lock(); defer st.mu.Unlock(); return len(st.chat) > 0 })

	st.mu.Lock()
	defer st.mu.Unlock()

	if len(st.chat) != 1 || st.chat[0].Msg.Kind != "text" {
		t.Fatalf("archived rows %+v", st.chat)
	}

	if feed := r.Chat; len(feed) < 2 || feed[0].Kind != "system" {
		t.Fatalf("join lines should still be in the feed: %+v", feed)
	}
}

func TestNetsSumToZeroMidRound(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit", "kiran")
	do(t, r, "ram", In{T: "start"})
	bootAll(t, r, ps)
	do(t, r, view(r, "ram").Round.Turn, In{T: "act", Act: "chaal", Raise: true})

	sum := 0
	for _, m := range view(r, "ram").Members {
		sum += m.Net
	}

	if sum != 0 {
		t.Fatalf("mid-round nets sum to %d", sum)
	}
}

func TestBankRequestsAreVisibleToEveryone(t *testing.T) {
	r, ps := setup(t, nil, "ram", "ankit", "kiran")

	do(t, r, "ankit", In{T: "loan", Amount: 50})
	do(t, r, "ankit", In{T: "borrow", Lender: "ram", Amount: 20})

	if loans := view(r, "kiran").Loans; len(loans) != 1 || loans[0].Kind != "bank" || loans[0].From != "ankit" {
		t.Fatalf("kiran should see only the Bank request: %+v", loans)
	}

	do(t, r, "ram", In{T: "loanDecision", ReqID: view(r, "ram").Loans[0].ID, Approve: true})

	ps[2].conn.mu.Lock()
	defer ps[2].conn.mu.Unlock()

	for _, o := range ps[2].conn.out {
		if o.T == "chat" && o.Msg.Tag == "bank" && o.Msg.Text == "The Bank lent ankit 50" {
			return
		}
	}

	t.Fatal("kiran never got the Bank note")
}

func TestJoinMidRoundWaitsForNextRound(t *testing.T) {
	m := NewManager(nil, nopLog{})
	s, err := m.Create(&fakeConn{}, "Game", User{ID: "ram", Name: "Ram"})
	if err != nil {
		t.Fatal(err)
	}

	r := s.Room
	if _, err := m.Join(&fakeConn{}, r.Code, User{ID: "ankit", Name: "Ankit"}); err != nil {
		t.Fatal(err)
	}

	do(t, r, "ram", In{T: "start"})
	do(t, r, "ram", In{T: "act", Act: "boot", Pay: true})
	do(t, r, "ankit", In{T: "act", Act: "boot", Pay: true})

	if _, err := m.Join(&fakeConn{}, r.Code, User{ID: "kiran", Name: "Kiran"}); err != nil {
		t.Fatal(err)
	}

	v := view(r, "kiran")
	for _, p := range v.Round.Players {
		if p.ID == "kiran" {
			t.Fatal("a mid-round joiner was dealt into the running round")
		}
	}

	if v.Members[2].Balance != v.Members[2].BuyIn {
		t.Fatalf("mid-round joiner paid something: %+v", v.Members[2])
	}

	// Finish the round; Kiran is dealt in at the next boot.
	turn := v.Round.Turn
	do(t, r, turn, In{T: "act", Act: "pack"})
	waitFor(t, func() bool { return view(r, "kiran").RoundNo == 2 })

	if lg := view(r, "kiran").Round.Legal; lg.BootDue == 0 {
		t.Fatalf("kiran should owe the boot in round 2: %+v", lg)
	}
}
