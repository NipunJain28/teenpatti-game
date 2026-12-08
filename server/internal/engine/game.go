package engine

import (
	"fmt"
	"sort"
)

type Phase string

const (
	PhaseBoot     Phase = "boot"
	PhaseBetting  Phase = "betting"
	PhaseSideShow Phase = "sideshow"
	PhaseEnded    Phase = "ended"
)

type Status string

const (
	StatusWaiting Status = "waiting"
	StatusActive  Status = "active"
	StatusPacked  Status = "packed"
	StatusSitOut  Status = "sitout"
)

type EndReason string

const (
	EndLastStanding EndReason = "last-standing"
	EndShow         EndReason = "show"
	EndPotLimit     EndReason = "pot-limit"
	EndTooFew       EndReason = "not-enough-players"
)

type Config struct {
	Boot     int `json:"boot"`
	PotLimit int `json:"potLimit"`
	// SeenCanShowBlind: classic house rule is false — a seen player may not ask a blind player for a show.
	SeenCanShowBlind bool `json:"seenCanShowBlind"`
}

type Player struct {
	ID       string `json:"id"`
	Balance  int    `json:"balance"`
	Status   Status `json:"status"`
	Seen     bool   `json:"seen"`
	Cards    []Card `json:"cards"`
	Invested int    `json:"invested"`
}

type Reveal struct {
	All     bool     `json:"all"`
	To      []string `json:"to"`
	Players []string `json:"players"`
}

type Result struct {
	Reason  EndReason         `json:"reason"`
	Winners []string          `json:"winners"`
	Payouts map[string]int    `json:"payouts"`
	Hands   map[string]string `json:"hands"`
}

type SideShow struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Round struct {
	Phase    Phase     `json:"phase"`
	Variant  Variant   `json:"variant"`
	Config   Config    `json:"config"`
	Dealer   int       `json:"dealer"`
	Turn     int       `json:"turn"`
	Stake    int       `json:"stake"` // the blind stake; seen players bet 2× this
	Pot      int       `json:"pot"`
	Players  []*Player `json:"players"`
	Deck     []Card    `json:"deck"`
	SideShow *SideShow `json:"sideShow"`
	Reveals  []Reveal  `json:"reveals"`
	Result   *Result   `json:"result"`
}

type ActionType string

const (
	ActBoot          ActionType = "boot"
	ActSee           ActionType = "see"
	ActChaal         ActionType = "chaal"
	ActPack          ActionType = "pack"
	ActSideShow      ActionType = "sideshow"
	ActSideShowReply ActionType = "sideshowReply"
	ActShow          ActionType = "show"
	ActCredit        ActionType = "credit" // loans and friend transfers; negative takes coins away
)

type Action struct {
	Type   ActionType `json:"type"`
	Player string     `json:"player"`
	Pay    bool       `json:"pay,omitempty"`
	Raise  bool       `json:"raise,omitempty"`
	Accept bool       `json:"accept,omitempty"`
	Amount int        `json:"amount,omitempty"`
}

type Event struct {
	Type   string    `json:"type"`
	Player string    `json:"player,omitempty"`
	Amount int       `json:"amount,omitempty"`
	Kind   string    `json:"kind,omitempty"`
	From   string    `json:"from,omitempty"`
	To     string    `json:"to,omitempty"`
	Loser  string    `json:"loser,omitempty"`
	Reason EndReason `json:"reason,omitempty"`
}

type RuleError struct {
	Code string
	Msg  string
}

func (e *RuleError) Error() string { return e.Msg }

func ruleErr(code, format string, a ...any) error {
	return &RuleError{Code: code, Msg: fmt.Sprintf(format, a...)}
}

type Seat struct {
	ID      string
	Balance int
}

func StartRound(seats []Seat, dealer int, v Variant, cfg Config, rng Rng) (*Round, error) {
	if len(seats) < 2 {
		return nil, ruleErr("players", "need at least 2 players")
	}

	r := &Round{
		Phase: PhaseBoot, Variant: v, Config: cfg, Dealer: dealer % len(seats), Turn: -1,
		Stake: cfg.Boot, Deck: Shuffle(NewDeck(), rng),
	}
	for _, s := range seats {
		r.Players = append(r.Players, &Player{ID: s.ID, Balance: s.Balance, Status: StatusWaiting})
	}

	return r, nil
}

func (r *Round) Clone() *Round {
	c := *r
	c.Players = make([]*Player, len(r.Players))

	for i, p := range r.Players {
		cp := *p
		cp.Cards = append([]Card(nil), p.Cards...)
		c.Players[i] = &cp
	}

	c.Deck = append([]Card(nil), r.Deck...)
	c.Reveals = append([]Reveal(nil), r.Reveals...)

	if r.SideShow != nil {
		ss := *r.SideShow
		c.SideShow = &ss
	}

	return &c
}

func (r *Round) index(id string) int {
	for i, p := range r.Players {
		if p.ID == id {
			return i
		}
	}

	return -1
}

func (r *Round) Active() []*Player {
	var out []*Player

	for _, p := range r.Players {
		if p.Status == StatusActive {
			out = append(out, p)
		}
	}

	return out
}

func (r *Round) step(from, dir int) int {
	n := len(r.Players)
	for k := 1; k <= n; k++ {
		i := ((from+dir*k)%n + n) % n
		if r.Players[i].Status == StatusActive {
			return i
		}
	}

	return -1
}

func (r *Round) nextActive(from int) int { return r.step(from, 1) }
func (r *Round) prevActive(from int) int { return r.step(from, -1) }

// order is the seat position counted from the player left of the dealer.
func (r *Round) order(i int) int {
	n := len(r.Players)
	return (i - r.Dealer - 1 + n) % n
}

// BetAmount for a chaal, side show or show (raise doubles it), before the pot-limit cut.
func (r *Round) BetAmount(p *Player, raise bool) int {
	a := r.Stake
	if p.Seen {
		a *= 2
	}

	if raise {
		a *= 2
	}

	return a
}

func (r *Round) cut(amount int) int { return max(0, min(amount, r.Config.PotLimit-r.Pot)) }

func (r *Round) pay(p *Player, amount int, kind string, ev *[]Event) error {
	if p.Balance < amount {
		return ruleErr("insufficient", "needs %d, has %d", amount, p.Balance)
	}

	p.Balance -= amount
	p.Invested += amount
	r.Pot += amount
	*ev = append(*ev, Event{Type: "bet", Player: p.ID, Amount: amount, Kind: kind})

	return nil
}

func (r *Round) requireTurn(i int) error {
	if r.Phase != PhaseBetting {
		return ruleErr("phase", "not allowed during %s", r.Phase)
	}

	if r.Turn != i {
		return ruleErr("turn", "not your turn")
	}

	return nil
}

func (r *Round) finish(winners []int, reason EndReason, shown []int, ev *[]Event) {
	sort.Slice(winners, func(a, b int) bool { return r.order(winners[a]) < r.order(winners[b]) })

	share := r.Pot / len(winners)
	rest := r.Pot - share*len(winners)
	res := &Result{Reason: reason, Payouts: map[string]int{}, Hands: map[string]string{}}

	for _, w := range winners {
		p := r.Players[w]
		amt := share
		if rest > 0 {
			amt++
			rest--
		}

		p.Balance += amt
		res.Payouts[p.ID] = amt
		res.Winners = append(res.Winners, p.ID)
		*ev = append(*ev, Event{Type: "win", Player: p.ID, Amount: amt})
	}

	if len(shown) > 0 {
		rv := Reveal{All: true}
		for _, i := range shown {
			rv.Players = append(rv.Players, r.Players[i].ID)
			res.Hands[r.Players[i].ID] = HandLabel(r.Players[i].Cards, r.Variant)
		}

		r.Reveals = append(r.Reveals, rv)
	}

	r.Pot, r.Phase, r.Turn, r.SideShow, r.Result = 0, PhaseEnded, -1, nil, res
	*ev = append(*ev, Event{Type: "ended", Reason: reason})
}

func (r *Round) activeIdx() []int {
	var out []int

	for i, p := range r.Players {
		if p.Status == StatusActive {
			out = append(out, i)
		}
	}

	return out
}

func (r *Round) showdown(reason EndReason, ev *[]Event) {
	act := r.activeIdx()
	best := []int{act[0]}

	for _, i := range act[1:] {
		switch d := CompareHands(r.Players[i].Cards, r.Players[best[0]].Cards, r.Variant); {
		case d > 0:
			best = []int{i}
		case d == 0:
			best = append(best, i)
		}
	}

	r.finish(best, reason, act, ev)
}

func (r *Round) afterBet(from int, ev *[]Event) {
	if r.Pot >= r.Config.PotLimit {
		r.showdown(EndPotLimit, ev)
		return
	}

	r.Turn = r.nextActive(from)
}

func (r *Round) endIfOneLeft(ev *[]Event) bool {
	act := r.activeIdx()
	if len(act) == 1 {
		r.finish(act, EndLastStanding, nil, ev)
		return true
	}

	return false
}

func (r *Round) deal(ev *[]Event) {
	act := r.activeIdx()
	if len(act) < 2 {
		for _, i := range act {
			p := r.Players[i]
			p.Balance += p.Invested
			*ev = append(*ev, Event{Type: "refund", Player: p.ID, Amount: p.Invested})
			p.Invested = 0
		}

		r.Pot, r.Phase = 0, PhaseEnded
		r.Result = &Result{Reason: EndTooFew, Payouts: map[string]int{}, Hands: map[string]string{}}
		*ev = append(*ev, Event{Type: "ended", Reason: EndTooFew})

		return
	}

	sort.Slice(act, func(a, b int) bool { return r.order(act[a]) < r.order(act[b]) })

	for range 3 {
		for _, i := range act {
			r.Players[i].Cards = append(r.Players[i].Cards, r.Deck[len(r.Deck)-1])
			r.Deck = r.Deck[:len(r.Deck)-1]
		}
	}

	r.Phase = PhaseBetting
	*ev = append(*ev, Event{Type: "dealt"})

	if r.Pot >= r.Config.PotLimit {
		r.showdown(EndPotLimit, ev)
		return
	}

	r.Turn = r.nextActive(r.Dealer)
}

// Apply validates and applies an action to a copy of the round; the input is never changed.
func Apply(in *Round, a Action) (*Round, []Event, error) {
	if in.Phase == PhaseEnded && a.Type != ActCredit {
		return nil, nil, ruleErr("phase", "round is over")
	}

	r := in.Clone()
	i := r.index(a.Player)

	if i < 0 {
		return nil, nil, ruleErr("player", "not in this round")
	}

	var ev []Event

	if err := r.apply(i, a, &ev); err != nil {
		return nil, nil, err
	}

	return r, ev, nil
}

func (r *Round) apply(i int, a Action, ev *[]Event) error {
	p := r.Players[i]

	switch a.Type {
	case ActBoot:
		return r.applyBoot(p, a.Pay, ev)
	case ActSee:
		if p.Status != StatusActive || r.Phase == PhaseBoot {
			return ruleErr("status", "cannot see now")
		}

		if p.Seen {
			return ruleErr("seen", "already seen")
		}

		p.Seen = true
		*ev = append(*ev, Event{Type: "seen", Player: p.ID})
	case ActChaal:
		if err := r.requireTurn(i); err != nil {
			return err
		}

		kind := "chaal"
		if a.Raise {
			kind = "raise"
		}

		if err := r.pay(p, r.cut(r.BetAmount(p, a.Raise)), kind, ev); err != nil {
			return err
		}

		if a.Raise {
			r.Stake *= 2
		}

		r.afterBet(i, ev)
	case ActPack:
		return r.applyPack(i, ev)
	case ActSideShow:
		return r.applySideShow(i, ev)
	case ActSideShowReply:
		return r.applySideShowReply(p, a.Accept, ev)
	case ActShow:
		return r.applyShow(i, ev)
	case ActCredit:
		if p.Balance+a.Amount < 0 {
			return ruleErr("credit", "balance cannot go below 0")
		}

		p.Balance += a.Amount
		*ev = append(*ev, Event{Type: "credit", Player: p.ID, Amount: a.Amount})
	default:
		return ruleErr("action", "unknown action %q", a.Type)
	}

	return nil
}

func (r *Round) applyBoot(p *Player, payBoot bool, ev *[]Event) error {
	if r.Phase != PhaseBoot || p.Status != StatusWaiting {
		return ruleErr("phase", "boot already decided")
	}

	if payBoot {
		if err := r.pay(p, r.Config.Boot, "boot", ev); err != nil {
			return err
		}

		p.Status = StatusActive
	} else {
		p.Status = StatusSitOut
	}

	for _, x := range r.Players {
		if x.Status == StatusWaiting {
			return nil
		}
	}

	r.deal(ev)

	return nil
}

func (r *Round) applyPack(i int, ev *[]Event) error {
	p := r.Players[i]
	if p.Status != StatusActive || r.Phase == PhaseBoot {
		return ruleErr("status", "cannot pack now")
	}

	p.Status = StatusPacked
	*ev = append(*ev, Event{Type: "packed", Player: p.ID, Kind: "chose"})

	if ss := r.SideShow; ss != nil && (ss.From == p.ID || ss.To == p.ID) {
		from := r.index(ss.From)
		r.SideShow, r.Phase = nil, PhaseBetting

		if !r.endIfOneLeft(ev) {
			r.Turn = r.nextActive(from)
		}

		return nil
	}

	if !r.endIfOneLeft(ev) && r.Turn == i {
		r.Turn = r.nextActive(i)
	}

	return nil
}

func (r *Round) applySideShow(i int, ev *[]Event) error {
	if err := r.requireTurn(i); err != nil {
		return err
	}

	p := r.Players[i]
	if !p.Seen {
		return ruleErr("sideshow", "only a seen player can ask for a side show")
	}

	if len(r.Active()) <= 2 {
		return ruleErr("sideshow", "two players left — ask for a show")
	}

	prev := r.Players[r.prevActive(i)]
	if !prev.Seen {
		return ruleErr("sideshow", "the previous player is blind")
	}

	if err := r.pay(p, r.cut(r.BetAmount(p, false)), "sideshow", ev); err != nil {
		return err
	}

	if r.Pot >= r.Config.PotLimit {
		r.showdown(EndPotLimit, ev)
		return nil
	}

	r.Phase = PhaseSideShow
	r.SideShow = &SideShow{From: p.ID, To: prev.ID}
	*ev = append(*ev, Event{Type: "sideshowAsked", From: p.ID, To: prev.ID})

	return nil
}

func (r *Round) applySideShowReply(p *Player, accept bool, ev *[]Event) error {
	if r.Phase != PhaseSideShow || r.SideShow == nil || r.SideShow.To != p.ID {
		return ruleErr("sideshow", "no side show for you")
	}

	fromI := r.index(r.SideShow.From)
	from := r.Players[fromI]

	if accept {
		loser := from
		if CompareHands(from.Cards, p.Cards, r.Variant) > 0 {
			loser = p
		}

		loser.Status = StatusPacked
		r.Reveals = append(r.Reveals, Reveal{To: []string{from.ID, p.ID}, Players: []string{from.ID, p.ID}})
		*ev = append(*ev,
			Event{Type: "sideshowResult", From: from.ID, To: p.ID, Loser: loser.ID},
			Event{Type: "packed", Player: loser.ID, Kind: "sideshow"})
	} else {
		*ev = append(*ev, Event{Type: "sideshowDenied", From: from.ID, To: p.ID})
	}

	r.SideShow, r.Phase = nil, PhaseBetting
	if !r.endIfOneLeft(ev) {
		r.Turn = r.nextActive(fromI)
	}

	return nil
}

func (r *Round) applyShow(i int, ev *[]Event) error {
	if err := r.requireTurn(i); err != nil {
		return err
	}

	act := r.activeIdx()
	if len(act) != 2 {
		return ruleErr("show", "show is only allowed when two players are left")
	}

	oi := act[0]
	if oi == i {
		oi = act[1]
	}

	p, opp := r.Players[i], r.Players[oi]
	if !r.Config.SeenCanShowBlind && p.Seen && !opp.Seen {
		return ruleErr("show", "a seen player cannot ask a blind player for a show")
	}

	if err := r.pay(p, r.cut(r.BetAmount(p, false)), "show", ev); err != nil {
		return err
	}

	winner := oi // on a tie the player who asked loses
	if CompareHands(p.Cards, opp.Cards, r.Variant) > 0 {
		winner = i
	}

	r.finish([]int{winner}, EndShow, []int{i, oi}, ev)

	return nil
}
