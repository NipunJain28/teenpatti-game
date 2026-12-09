package room

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"teenpatti/internal/engine"
)

const (
	StatusLobby   = "lobby"
	StatusPlaying = "playing"
	StatusPaused  = "paused"
	StatusEnded   = "ended"

	maxChat       = 200
	maxVoiceBytes = 600 << 10
	maxMembers    = 7
)

var (
	NextRoundDelay = 6 * time.Second
	BootSeconds    = 20
)

// Logger is the slice of GoFr's logger the room uses.
type Logger interface {
	Errorf(format string, args ...any)
}

// Room state; exported fields are the persisted snapshot.
type Room struct {
	Code        string                    `json:"code"`
	Title       string                    `json:"title"`
	AdminID     string                    `json:"adminId"`
	Status      string                    `json:"status"`
	Config      Config                    `json:"config"`
	Members     []*Member                 `json:"members"`
	Homes       []Home                    `json:"homes"`
	Home        string                    `json:"home"`
	RoundNo     int                       `json:"roundNo"`
	DealerID    string                    `json:"dealerId"`
	NextVariant engine.Variant            `json:"nextVariant"`
	Round       *engine.Round             `json:"round"`
	Loans       []*LoanRequest            `json:"loans"`
	FriendDebts map[string]map[string]int `json:"friendDebts"` // borrower → lender → coins
	Chat        []ChatMsg                 `json:"chat"`

	EndAfterRound bool      `json:"endAfterRound,omitempty"`
	EndedAt       time.Time `json:"endedAt,omitzero"`

	mu       sync.Mutex
	conns    map[string]map[Conn]bool
	w        *Writer
	log      Logger
	rng      engine.Rng
	timer    *time.Timer
	timerKey string
	deadline time.Time
	botTimer *time.Timer
	botSeq   int
	botHand  map[string]float64 // this round's strength per bot, computed once

	emptySince time.Time // when the last player disconnected
}

type ruleError struct{ msg string }

func (e ruleError) Error() string { return e.msg }

func fail(format string, a ...any) error { return ruleError{fmt.Sprintf(format, a...)} }

func (r *Room) attach(w *Writer, log Logger, rng engine.Rng) {
	r.w, r.log, r.rng = w, log, rng
	r.conns = map[string]map[Conn]bool{}

	if r.FriendDebts == nil {
		r.FriendDebts = map[string]map[string]int{}
	}
}

func (r *Room) member(id string) *Member {
	for _, m := range r.Members {
		if m.ID == id {
			return m
		}
	}

	return nil
}

func (r *Room) name(id string) string {
	if m := r.member(id); m != nil {
		return m.Name
	}

	return "Someone"
}

func firstName(name string) string {
	f := strings.Fields(name)
	if len(f) == 0 {
		return ""
	}

	return f[0]
}

func (r *Room) addMember(u User) (*Member, error) {
	name := strings.TrimSpace(u.Name)
	if u.ID == "" || name == "" {
		return nil, fail("sign in to join")
	}

	if len(r.Members) >= maxMembers {
		return nil, fail("this room is full (%d players)", maxMembers)
	}

	buyIn := r.Config.BuyIn()
	m := &Member{
		ID: u.ID, Name: name, Avatar: u.Avatar, Color: palette[len(r.Members)%len(palette)],
		Balance: buyIn, BuyIn: buyIn, JoinedAt: time.Now(),
	}
	r.Members = append(r.Members, m)

	home := firstName(name) + "'s Home"
	if !r.hasHome(home) {
		r.Homes = append(r.Homes, Home{Name: home, Theme: Themes[len(r.Homes)%len(Themes)]})
	}

	if r.Home == "" {
		r.Home = home
	}

	r.ledger(m.ID, "buy_in", buyIn, "")
	r.system(fmt.Sprintf("%s joined with %d coins", name, buyIn))

	return m, nil
}

func (r *Room) hasHome(name string) bool {
	for _, h := range r.Homes {
		if strings.EqualFold(h.Name, name) {
			return true
		}
	}

	return false
}

func (r *Room) theme() string {
	for _, h := range r.Homes {
		if h.Name == r.Home {
			return h.Theme
		}
	}

	return Themes[0]
}

func (r *Room) inRound(id string) bool {
	if r.Round == nil {
		return false
	}

	for _, p := range r.Round.Players {
		if p.ID == id {
			return true
		}
	}

	return false
}

// syncBalances copies the round's balances back to members.
func (r *Room) syncBalances() {
	if r.Round == nil {
		return
	}

	for _, p := range r.Round.Players {
		if m := r.member(p.ID); m != nil {
			m.Balance = p.Balance
		}
	}
}

// credit moves coins in or out of a member, through the round when they are in it.
func (r *Room) credit(id string, amount int) error {
	if r.inRound(id) {
		next, _, err := engine.Apply(r.Round, engine.Action{Type: engine.ActCredit, Player: id, Amount: amount})
		if err != nil {
			return fail("not enough coins")
		}

		r.Round = next
		r.syncBalances()

		return nil
	}

	m := r.member(id)
	if m.Balance+amount < 0 {
		return fail("not enough coins")
	}

	m.Balance += amount

	return nil
}

func (r *Room) friendDebt(id string) int {
	owed := 0
	for _, amt := range r.FriendDebts[id] {
		owed += amt
	}

	for _, lenders := range r.FriendDebts {
		owed -= lenders[id]
	}

	return owed
}

// standing counts coins a player has in an unfinished pot as still theirs, so nets always sum to 0.
func (r *Room) standing(m *Member) engine.Standing {
	bal := m.Balance

	if r.Round != nil && r.Round.Phase != engine.PhaseEnded {
		for _, p := range r.Round.Players {
			if p.ID == m.ID {
				bal += p.Invested
			}
		}
	}

	return engine.Standing{ID: m.ID, Balance: bal, BuyIn: m.BuyIn, BankLoan: m.BankLoan, FriendDebt: r.friendDebt(m.ID)}
}

func (r *Room) ledger(member, kind string, amount int, ref string) {
	if r.w != nil {
		r.w.addLedger(LedgerEntry{Room: r.Code, RoundNo: r.RoundNo, Member: member, Kind: kind, Amount: amount, Ref: ref})
	}
}

func (r *Room) system(text string) {
	r.pushChat(ChatMsg{Kind: "system", Text: text})
}

func (r *Room) bankNote(text string) {
	r.pushChat(ChatMsg{Kind: "system", Text: text, Tag: "bank"})
}

func (r *Room) pushChat(m ChatMsg) {
	m.ID = randomID(6)
	m.At = time.Now()
	r.Chat = append(r.Chat, m)

	if len(r.Chat) > maxChat {
		r.Chat = r.Chat[len(r.Chat)-maxChat:]
	}

	// Game-feed lines live in the room snapshot; only people's messages are archived.
	if r.w != nil && m.Kind != "system" {
		r.w.addChat(r.Code, m)
	}

	r.sendAll(Out{T: "chat", Msg: &m})
}

// persist only marks the room dirty; the Writer snapshots it off the hot path.
func (r *Room) persist() {
	if r.w != nil {
		r.w.markDirty(r)
	}
}

// snapshot is called by the Writer; it takes the room lock only to copy state.
func (r *Room) snapshot() (Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	b, err := json.Marshal(r)
	if err != nil {
		return Snapshot{Code: r.Code}, err
	}

	snap := Snapshot{Code: r.Code, Status: r.Status, JSON: string(b)}
	for _, m := range r.Members {
		if m.Bot {
			continue // bots have no profile
		}

		st := r.standing(m)
		snap.Players = append(snap.Players, PlayerRow{
			Room: r.Code, UserID: m.ID, Title: r.Title, Home: r.Home, JoinedAt: m.JoinedAt, BuyIn: m.BuyIn,
			Balance: m.Balance, BankLoan: m.BankLoan, FriendDebt: st.FriendDebt, Net: st.Net(),
			RoundsPlayed: m.RoundsPlayed, RoundsWon: m.RoundsWon, BiggestWin: m.BiggestWin, BestHand: m.BestHand,
		})
	}

	return snap, nil
}

func (r *Room) sendAll(o Out) {
	for _, conns := range r.conns {
		for c := range conns {
			_ = c.Send(o)
		}
	}
}

func (r *Room) sendTo(id string, o Out) {
	for c := range r.conns[id] {
		_ = c.Send(o)
	}
}

// broadcast persists the room and sends each member their own view.
func (r *Room) broadcast() {
	r.persist()

	for id, conns := range r.conns {
		v := r.viewFor(id)
		for c := range conns {
			_ = c.Send(Out{T: "state", Room: v})
		}
	}
}

func (r *Room) viewFor(viewer string) *View {
	v := &View{
		Code: r.Code, Title: r.Title, AdminID: r.AdminID, Status: r.Status, Home: r.Home, Theme: r.theme(),
		Homes: r.Homes, Config: r.Config, RoundNo: r.RoundNo, DealerID: r.DealerID, NextVariant: r.NextVariant,
		EndAfterRound: r.EndAfterRound, EndedAt: r.EndedAt,
	}
	if !r.deadline.IsZero() {
		v.Deadline = r.deadline.UnixMilli()
	}

	var nets []engine.Net

	for _, m := range r.Members {
		st := r.standing(m)
		v.Members = append(v.Members, MemberView{
			ID: m.ID, Name: m.Name, Avatar: m.Avatar, Color: m.Color, Connected: m.present(), Bot: m.Bot, Balance: m.Balance, BuyIn: m.BuyIn,
			BankLoan: m.BankLoan, FriendDebt: st.FriendDebt, Net: st.Net(), SittingOut: m.SittingOut, Left: m.Left,
		})
		nets = append(nets, engine.Net{ID: m.ID, Net: st.Net()})
	}

	v.Settlement = engine.SettleUp(nets)

	if r.Round != nil {
		rv := r.Round.ViewFor(viewer)
		v.Round = &rv
	}

	for _, l := range r.Loans {
		if l.Status != "pending" {
			continue
		}

		// Bank requests are public at the table; friend loans stay between the two players.
		if l.Kind == "bank" || l.From == viewer || l.Lender == viewer {
			v.Loans = append(v.Loans, *l)
		}
	}

	for from, lenders := range r.FriendDebts {
		for to, amt := range lenders {
			if amt > 0 {
				v.Debts = append(v.Debts, Debt{From: from, To: to, Amount: amt})
			}
		}
	}

	return v
}

// Handle runs one client message from member id. Rule errors are returned for the client to show.
func (r *Room) Handle(id string, in In) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	m := r.member(id)
	if m == nil {
		return fail("you are not in this room")
	}

	if r.Status == StatusEnded {
		return fail("this game has ended")
	}

	var err error

	switch in.T {
	case "config":
		err = r.configure(m, in.Config)
	case "addHome":
		err = r.addHome(m, in.Home, in.Theme)
	case "chooseHome":
		err = r.chooseHome(m, in.Home, in.Theme)
	case "homeTheme":
		err = r.homeTheme(m, in.Home, in.Theme)
	case "seatOrder":
		err = r.seatOrder(m, in.Order)
	case "start":
		err = r.start(m)
	case "pause":
		err = r.pause(m)
	case "end":
		err = r.end(m)
	case "leave":
		err = r.leaveGame(m)
	case "act":
		err = r.act(m, in)
	case "chooseVariant":
		err = r.chooseVariant(m, in.Variant)
	case "addBot":
		err = r.addBot(m)
	case "removeBot":
		err = r.removeBot(m, in.To)
	case "sitOut":
		m.SittingOut = in.Accept
	case "loan":
		err = r.requestBankLoan(m, in.Amount)
	case "loanDecision":
		err = r.decideBankLoan(m, in.ReqID, in.Approve)
	case "borrow":
		err = r.requestFriendLoan(m, in.Lender, in.Amount)
	case "lendReply":
		err = r.replyFriendLoan(m, in.ReqID, in.Approve)
	case "repay":
		err = r.repay(m, in.To, in.Amount)
	case "chat":
		return r.chat(m, in.Text)
	case "rtc":
		r.sendTo(in.To, Out{T: "rtc", From: m.ID, Data: in.Data})
		return nil
	default:
		return fail("unknown message %q", in.T)
	}

	if err != nil {
		return err
	}

	r.broadcast()

	if r.botTimer == nil {
		r.armBot() // e.g. a friend asked a bot for a loan
	}

	return nil
}

func (r *Room) requireAdmin(m *Member) error {
	if m.ID != r.AdminID {
		return fail("only the Admin can do that")
	}

	return nil
}

func (r *Room) configure(m *Member, c *Config) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	if c == nil {
		return fail("missing settings")
	}

	if err := c.Validate(); err != nil {
		return fail("%s", err.Error())
	}

	if r.Status == StatusLobby && c.BuyIn() != r.Config.BuyIn() {
		// Nobody has played yet: re-issue everyone's starting coins.
		for _, x := range r.Members {
			diff := c.BuyIn() - x.BuyIn
			x.BuyIn += diff
			x.Balance += diff
			r.ledger(x.ID, "buy_in", diff, "config")
		}
	} else if c.BuyIn() != r.Config.BuyIn() {
		return fail("starting coins can only change before the first round")
	}

	r.Config = *c
	if c.VariantMode != "dealer" {
		r.NextVariant = engine.Variant(c.VariantMode)
	}

	return nil
}

func (r *Room) addHome(m *Member, name, theme string) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	name = strings.TrimSpace(name)
	if name == "" || r.hasHome(name) {
		return fail("pick a new home name")
	}

	if !validTheme(theme) {
		theme = Themes[len(r.Homes)%len(Themes)]
	}

	r.Homes = append(r.Homes, Home{Name: name, Theme: theme})

	return nil
}

func validTheme(t string) bool {
	for _, x := range Themes {
		if x == t {
			return true
		}
	}

	return false
}

func (r *Room) chooseHome(m *Member, name, theme string) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	for i, h := range r.Homes {
		if h.Name == name {
			if validTheme(theme) {
				r.Homes[i].Theme = theme
			}

			if r.Home != name {
				r.Home = name
				r.system("We're playing at " + name)
			}

			return nil
		}
	}

	return fail("no home called %s", name)
}

// homeTheme changes a home's look without changing where the game is.
func (r *Room) homeTheme(m *Member, name, theme string) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	if !validTheme(theme) {
		return fail("unknown theme")
	}

	for i, h := range r.Homes {
		if h.Name == name {
			r.Homes[i].Theme = theme
			return nil
		}
	}

	return fail("no home called %s", name)
}

func (r *Room) seatOrder(m *Member, order []string) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	if len(order) != len(r.Members) {
		return fail("seat order must list every player")
	}

	next := make([]*Member, 0, len(order))
	seen := map[string]bool{}

	for _, id := range order {
		x := r.member(id)
		if x == nil || seen[id] {
			return fail("bad seat order")
		}

		seen[id] = true
		next = append(next, x)
	}

	r.Members = next

	return nil
}

func (r *Room) start(m *Member) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	if r.Status == StatusPlaying {
		return fail("the game is already running")
	}

	r.Status = StatusPlaying
	if r.Round == nil || r.Round.Phase == engine.PhaseEnded {
		return r.newRound()
	}

	r.armTimer()

	return nil
}

func (r *Room) pause(m *Member) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	r.Status = StatusPaused
	r.system("The admin paused after this round")
	r.armTimer()

	return nil
}

func (r *Room) chooseVariant(m *Member, v string) error {
	if r.Config.VariantMode != "dealer" {
		return fail("the Admin has fixed the game type")
	}

	if m.ID != r.nextDealer() {
		return fail("only the next dealer picks the game")
	}

	if !engine.Variant(v).Valid() {
		return fail("unknown variant")
	}

	r.NextVariant = engine.Variant(v)

	return nil
}

func (r *Room) eligible() []*Member {
	var out []*Member

	for _, m := range r.Members {
		if !m.SittingOut && m.present() {
			out = append(out, m)
		}
	}

	return out
}

// nextDealer is one seat clockwise from the last dealer among players who can play.
func (r *Room) nextDealer() string {
	el := r.eligible()
	if len(el) == 0 {
		return ""
	}

	if r.DealerID == "" {
		return el[len(el)-1].ID // first round: the player before the first seat deals, so seat one acts first
	}

	start := 0
	for i, m := range r.Members {
		if m.ID == r.DealerID {
			start = i
		}
	}

	for k := 1; k <= len(r.Members); k++ {
		m := r.Members[(start+k)%len(r.Members)]
		if !m.SittingOut && m.present() {
			return m.ID
		}
	}

	return el[0].ID
}

func (r *Room) newRound() error {
	if r.EndAfterRound {
		r.finish("The game is over")
		return nil
	}

	el := r.eligible()
	if len(el) < 2 || !hasHuman(el) {
		r.Status = StatusPaused
		r.system("Waiting for at least 2 players")

		return nil
	}

	dealer := r.nextDealer()
	seats := make([]engine.Seat, len(el))
	dealerIdx := 0

	for i, m := range el {
		seats[i] = engine.Seat{ID: m.ID, Balance: m.Balance}
		if m.ID == dealer {
			dealerIdx = i
		}
	}

	v := r.NextVariant
	if !v.Valid() {
		v = engine.Classic
	}

	round, err := engine.StartRound(seats, dealerIdx, v, engine.Config{
		Boot: r.Config.Boot, PotLimit: r.Config.PotLimit, SeenCanShowBlind: r.Config.SeenCanShowBlind,
	}, r.rng)
	if err != nil {
		return fail("%s", err.Error())
	}

	r.RoundNo++
	r.botHand = nil
	r.DealerID = dealer
	r.Round = round
	r.system(fmt.Sprintf("Round %d · %s deals · %s · boot %d", r.RoundNo, r.name(dealer), variantName(v), r.Config.Boot))
	r.armTimer()

	return nil
}

func variantName(v engine.Variant) string {
	switch v {
	case engine.AK47:
		return "AK47"
	case engine.Muflis:
		return "Muflis"
	}

	return "Classic"
}

func (r *Room) act(m *Member, in In) error {
	if r.Round == nil {
		return fail("no round is running")
	}

	return r.applyAction(engine.Action{Type: engine.ActionType(in.Act), Player: m.ID, Pay: in.Pay, Raise: in.Raise, Accept: in.Accept})
}

func (r *Room) applyAction(a engine.Action) error {
	if a.Type == engine.ActCredit {
		return fail("use a loan for that")
	}

	next, events, err := engine.Apply(r.Round, a)
	if err != nil {
		var re *engine.RuleError
		if errors.As(err, &re) {
			return fail("%s", re.Msg)
		}

		return err
	}

	r.Round = next
	r.syncBalances()
	r.record(events)
	r.sendAll(Out{T: "events", Events: events})
	r.armTimer()

	return nil
}

// record writes money events to the ledger and posts game moves to the chat feed.
func (r *Room) record(events []engine.Event) {
	for _, e := range events {
		switch e.Type {
		case "bet":
			r.ledger(e.Player, e.Kind, -e.Amount, "")
			if e.Kind != "boot" {
				r.system(fmt.Sprintf("%s %s %d", r.name(e.Player), betVerb(e.Kind), e.Amount))
			}
		case "win":
			if mem := r.member(e.Player); mem != nil {
				mem.RoundsWon++
				mem.BiggestWin = max(mem.BiggestWin, e.Amount)
			}

			r.ledger(e.Player, "win", e.Amount, "")
			r.system(fmt.Sprintf("%s won %d", r.name(e.Player), e.Amount))
		case "ended":
			r.countRound()
		case "refund":
			r.ledger(e.Player, "refund", e.Amount, "")
		case "packed":
			if e.Kind == "chose" {
				r.system(r.name(e.Player) + " packed")
			}
		case "seen":
			r.system(r.name(e.Player) + " saw their cards")
		case "sideshowAsked":
			r.system(fmt.Sprintf("%s asked %s for a side show", r.name(e.From), r.name(e.To)))
		case "sideshowDenied":
			r.system(r.name(e.To) + " denied the side show")
		case "sideshowResult":
			r.system(fmt.Sprintf("Side show: %s packs", r.name(e.Loser)))
		}
	}
}

func betVerb(kind string) string {
	switch kind {
	case "raise":
		return "raised to"
	case "sideshow":
		return "paid for a side show:"
	case "show":
		return "asked for a show:"
	}

	return "chaal"
}

func (r *Room) requestBankLoan(m *Member, amount int) error {
	if amount < 1 {
		return fail("enter an amount")
	}

	if m.BankLoan+amount > r.Config.LoanLimit {
		return fail("the Bank's limit is %d; you have %d left", r.Config.LoanLimit, r.Config.LoanLimit-m.BankLoan)
	}

	admin := m.ID == r.AdminID // the admin runs the Bank, so their own loans need no approval

	for _, l := range r.Loans {
		if l.Kind == "bank" && l.From == m.ID && l.Status == "pending" {
			if admin {
				return r.payBankLoan(l)
			}

			return fail("you already have a loan request waiting")
		}
	}

	l := &LoanRequest{ID: randomID(6), Kind: "bank", From: m.ID, Amount: amount, Status: "pending"}
	r.Loans = append(r.Loans, l)

	if r.Config.AutoApproveLoans || admin {
		return r.payBankLoan(l)
	}

	r.system(fmt.Sprintf("%s asked the Bank for %d", m.Name, amount))

	return nil
}

func (r *Room) payBankLoan(l *LoanRequest) error {
	m := r.member(l.From)
	if m.BankLoan+l.Amount > r.Config.LoanLimit {
		l.Status = "rejected"
		return fail("that would go over the loan limit")
	}

	if err := r.credit(m.ID, l.Amount); err != nil {
		return err
	}

	l.Status = "approved"
	m.BankLoan += l.Amount
	r.ledger(m.ID, "bank_loan", l.Amount, l.ID)
	r.bankNote(fmt.Sprintf("The Bank lent %s %d", m.Name, l.Amount))

	return nil
}

func (r *Room) findLoan(id, kind string) *LoanRequest {
	for _, l := range r.Loans {
		if l.ID == id && l.Kind == kind && l.Status == "pending" {
			return l
		}
	}

	return nil
}

func (r *Room) decideBankLoan(m *Member, reqID string, approve bool) error {
	if err := r.requireAdmin(m); err != nil {
		return err
	}

	l := r.findLoan(reqID, "bank")
	if l == nil {
		return fail("that request is no longer open")
	}

	if approve {
		return r.payBankLoan(l)
	}

	l.Status = "rejected"
	r.bankNote(fmt.Sprintf("The Bank turned down %s's loan", r.name(l.From)))

	return nil
}

func (r *Room) requestFriendLoan(m *Member, lender string, amount int) error {
	if amount < 1 {
		return fail("enter an amount")
	}

	if lender == m.ID || r.member(lender) == nil {
		return fail("pick a friend to borrow from")
	}

	l := &LoanRequest{ID: randomID(6), Kind: "friend", From: m.ID, Lender: lender, Amount: amount, Status: "pending"}
	r.Loans = append(r.Loans, l)
	r.system(fmt.Sprintf("%s asked %s for %d", m.Name, r.name(lender), amount))

	return nil
}

func (r *Room) replyFriendLoan(m *Member, reqID string, accept bool) error {
	l := r.findLoan(reqID, "friend")
	if l == nil || l.Lender != m.ID {
		return fail("that request is no longer open")
	}

	if !accept {
		l.Status = "rejected"
		r.system(fmt.Sprintf("%s said no to %s", m.Name, r.name(l.From)))

		return nil
	}

	if err := r.transfer(m.ID, l.From, l.Amount); err != nil {
		return err
	}

	l.Status = "approved"
	r.addDebt(l.From, m.ID, l.Amount)
	r.ledger(m.ID, "p2p_loan", -l.Amount, l.ID)
	r.ledger(l.From, "p2p_loan", l.Amount, l.ID)
	r.system(fmt.Sprintf("%s lent %s %d", m.Name, r.name(l.From), l.Amount))

	return nil
}

func (r *Room) transfer(from, to string, amount int) error {
	if err := r.credit(from, -amount); err != nil {
		return fail("%s doesn't have %d coins free", r.name(from), amount)
	}

	if err := r.credit(to, amount); err != nil {
		_ = r.credit(from, amount)
		return err
	}

	return nil
}

func (r *Room) addDebt(borrower, lender string, amount int) {
	if r.FriendDebts[borrower] == nil {
		r.FriendDebts[borrower] = map[string]int{}
	}

	r.FriendDebts[borrower][lender] += amount
	if r.FriendDebts[borrower][lender] == 0 {
		delete(r.FriendDebts[borrower], lender)
	}
}

func (r *Room) repay(m *Member, to string, amount int) error {
	if amount < 1 {
		return fail("enter an amount")
	}

	if to == "bank" {
		if amount > m.BankLoan {
			return fail("you owe the Bank %d", m.BankLoan)
		}

		if err := r.credit(m.ID, -amount); err != nil {
			return err
		}

		m.BankLoan -= amount
		r.ledger(m.ID, "bank_repay", -amount, "")
		r.bankNote(fmt.Sprintf("%s paid the Bank back %d", m.Name, amount))

		return nil
	}

	owed := r.FriendDebts[m.ID][to]
	if amount > owed {
		return fail("you owe %s %d", r.name(to), owed)
	}

	if err := r.transfer(m.ID, to, amount); err != nil {
		return err
	}

	r.addDebt(m.ID, to, -amount)
	r.ledger(m.ID, "p2p_repay", -amount, to)
	r.ledger(to, "p2p_repay", amount, m.ID)
	r.system(fmt.Sprintf("%s paid %s back %d", m.Name, r.name(to), amount))

	return nil
}

func (r *Room) chat(m *Member, text string) error {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 500 {
		return fail("messages are 1–500 characters")
	}

	r.pushChat(ChatMsg{Kind: "text", From: m.ID, Text: text})

	return nil
}

// VoiceClip checks a recorded clip and returns its bytes; the caller uploads it outside the room lock.
func VoiceClip(in In) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(in.Audio)
	if err != nil || len(data) == 0 {
		return nil, fail("could not read that voice note")
	}

	if len(data) > maxVoiceBytes || in.Secs <= 0 || in.Secs > 60 {
		return nil, fail("voice notes can be up to 60 seconds")
	}

	if !strings.HasPrefix(in.Mime, "audio/") {
		return nil, fail("not an audio clip")
	}

	return data, nil
}

// PostVoice shares an uploaded voice note in the chat.
func (r *Room) PostVoice(id, url string, secs float64) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	m := r.member(id)
	if m == nil {
		return fail("you are not in this room")
	}

	if r.Status == StatusEnded {
		return fail("this game has ended")
	}

	r.pushChat(ChatMsg{Kind: "voice", From: m.ID, URL: url, Secs: secs})

	return nil
}

// countRound adds the finished round to each dealt player's stats.
func (r *Room) countRound() {
	for _, p := range r.Round.Players {
		mem := r.member(p.ID)
		if mem == nil || len(p.Cards) != 3 {
			continue
		}

		mem.RoundsPlayed++
		mem.BestHand = max(mem.BestHand, int(engine.Evaluate(p.Cards, r.Round.Variant).Category))
	}
}
