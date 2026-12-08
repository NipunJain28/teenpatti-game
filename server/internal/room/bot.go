package room

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"teenpatti/internal/engine"
)

// BotThink is the base pause before a bot acts; a random extra of up to the same is added.
var BotThink = 900 * time.Millisecond

var botNames = []string{"Raju", "Pappu", "Chintu", "Bunty", "Golu", "Sonu", "Tinku", "Munna", "Babloo", "Guddu"}

func (m *Member) present() bool { return m.Bot || m.connected > 0 }

// hasHuman stops bots playing on by themselves after everyone has left.
func hasHuman(ms []*Member) bool {
	for _, m := range ms {
		if !m.Bot {
			return true
		}
	}

	return false
}

func (r *Room) addBot(admin *Member) error {
	if err := r.requireAdmin(admin); err != nil {
		return err
	}

	if len(r.Members) >= maxMembers {
		return fail("this room is full (%d players)", maxMembers)
	}

	name := ""

	for _, n := range botNames {
		if !r.nameTaken(n) {
			name = n
			break
		}
	}

	if name == "" {
		return fail("no more bots can join")
	}

	buyIn := r.Config.BuyIn()
	m := &Member{
		ID: "bot-" + randomID(6), Name: name, Bot: true, Color: palette[len(r.Members)%len(palette)],
		Avatar:  Avatar{Kind: "character", Character: fmt.Sprintf("c%02d", rand.IntN(16)+1), Color: palette[rand.IntN(len(palette))]},
		Balance: buyIn, BuyIn: buyIn, JoinedAt: time.Now(),
	}
	r.Members = append(r.Members, m)
	r.ledger(m.ID, "buy_in", buyIn, "")
	r.system(fmt.Sprintf("%s (Bot) joined with %d coins", name, buyIn))

	return nil
}

// removeBot drops a bot before any round; after that it only leaves the table so the settlement still adds up.
func (r *Room) removeBot(admin *Member, id string) error {
	if err := r.requireAdmin(admin); err != nil {
		return err
	}

	b := r.member(id)
	if b == nil || !b.Bot {
		return fail("no such bot")
	}

	if r.RoundNo == 0 {
		for i, m := range r.Members {
			if m.ID == id {
				r.Members = append(r.Members[:i], r.Members[i+1:]...)
				break
			}
		}

		r.ledger(b.ID, "buy_in", -b.BuyIn, "removed")
		r.system(b.Name + " (Bot) left")

		return nil
	}

	b.SittingOut = !b.SittingOut
	if b.SittingOut {
		r.system(b.Name + " (Bot) sits out from next round")
	} else {
		r.system(b.Name + " (Bot) is back in")
	}

	return nil
}

func (r *Room) nameTaken(name string) bool {
	for _, m := range r.Members {
		if strings.EqualFold(firstName(m.Name), name) {
			return true
		}
	}

	return false
}

// armBot schedules the next bot decision; any later state change re-arms it and voids this one.
func (r *Room) armBot() {
	if r.botTimer != nil {
		r.botTimer.Stop()
		r.botTimer = nil
	}

	r.botSeq++

	if r.Status == StatusEnded || r.nextBotMove() == nil {
		return
	}

	seq := r.botSeq
	wait := BotThink + time.Duration(rand.Int64N(int64(BotThink)+1))

	if r.Round != nil && r.Round.Phase == engine.PhaseBoot {
		wait /= 3
	}

	r.botTimer = time.AfterFunc(wait, func() {
		r.mu.Lock()
		defer r.mu.Unlock()

		if seq != r.botSeq {
			return
		}

		if move := r.nextBotMove(); move != nil {
			move()
			r.broadcast()
			r.armBot()
		}
	})
}

// nextBotMove returns the one decision a bot owes right now, or nil.
func (r *Room) nextBotMove() func() {
	for _, l := range r.Loans {
		if lender := r.member(l.Lender); l.Kind == "friend" && l.Status == "pending" && lender != nil && lender.Bot {
			return func() { _ = r.replyFriendLoan(lender, l.ID, lender.Balance-l.Amount >= r.Config.BuyIn()/2) }
		}
	}

	rd := r.Round
	if rd == nil || rd.Phase == engine.PhaseEnded {
		return nil
	}

	switch rd.Phase {
	case engine.PhaseBoot:
		for _, p := range rd.Players {
			if b := r.member(p.ID); b != nil && b.Bot && p.Status == engine.StatusWaiting {
				return func() { r.botBoot(b) }
			}
		}
	case engine.PhaseSideShow:
		if b := r.member(rd.SideShow.To); b != nil && b.Bot {
			return func() {
				accept := r.strength(b.ID) >= 0.5
				_ = r.applyAction(engine.Action{Type: engine.ActSideShowReply, Player: b.ID, Accept: accept})
			}
		}
	case engine.PhaseBetting:
		if b := r.member(rd.Players[rd.Turn].ID); b != nil && b.Bot {
			return func() { r.botTurn(b) }
		}
	}

	return nil
}

// botBorrow tops a bot up from the Bank (no admin approval for bots) so it can pay need.
func (r *Room) botBorrow(b *Member, need int) bool {
	amount := min(r.Config.LoanLimit-b.BankLoan, max(need-b.Balance, r.Config.BuyIn()))
	if amount < need-b.Balance || amount <= 0 {
		return false
	}

	l := &LoanRequest{ID: randomID(6), Kind: "bank", From: b.ID, Amount: amount, Status: "pending"}
	r.Loans = append(r.Loans, l)

	return r.payBankLoan(l) == nil
}

func (r *Room) botBoot(b *Member) {
	boot := r.Round.Config.Boot
	if b.Balance < boot && !r.botBorrow(b, boot) {
		b.SittingOut = true
		r.system(b.Name + " is out of coins and sits out")
		_ = r.applyAction(engine.Action{Type: engine.ActBoot, Player: b.ID, Pay: false})

		return
	}

	_ = r.applyAction(engine.Action{Type: engine.ActBoot, Player: b.ID, Pay: true})
}

func (r *Room) botTurn(b *Member) {
	rd := r.Round
	lg := rd.Legal(b.ID)
	act := func(t engine.ActionType, raise bool) {
		if err := r.applyAction(engine.Action{Type: t, Player: b.ID, Raise: raise}); err != nil {
			_ = r.applyAction(engine.Action{Type: engine.ActPack, Player: b.ID})
		}
	}

	if b.Balance < lg.Chaal && !r.botBorrow(b, lg.Chaal) {
		act(engine.ActPack, false)
		return
	}

	var me *engine.Player

	for _, p := range rd.Players {
		if p.ID == b.ID {
			me = p
		}
	}

	if !me.Seen {
		// Blind play: look sooner as the pot grows.
		if rand.Float64() < 0.3+float64(rd.Pot)/float64(rd.Config.PotLimit) {
			act(engine.ActSee, false)
			return
		}

		act(engine.ActChaal, rand.Float64() < 0.1 && b.Balance >= lg.Raise)

		return
	}

	s := r.strength(b.ID)
	roll := rand.Float64()
	cheap := lg.Chaal*6 <= b.Balance

	switch {
	case s < 0.3 && roll > 0.12:
		act(engine.ActPack, false)
	case lg.Show > 0 && ((s >= 0.6 && roll < 0.45) || (s < 0.55 && roll < 0.35)):
		act(engine.ActShow, false)
	case s < 0.55 && !cheap:
		act(engine.ActPack, false)
	case lg.SideShow > 0 && s >= 0.45 && s < 0.8 && roll < 0.3:
		act(engine.ActSideShow, false)
	default:
		act(engine.ActChaal, s >= 0.8 && roll < 0.5 && b.Balance >= lg.Raise)
	}
}

// strength is the share of random hands this bot's cards beat (ties count half), for the round's variant.
func (r *Room) strength(id string) float64 {
	if s, ok := r.botHand[id]; ok {
		return s
	}

	s := r.estimate(id)
	if r.botHand == nil {
		r.botHand = map[string]float64{}
	}

	r.botHand[id] = s

	return s
}

func (r *Room) estimate(id string) float64 {
	var cards []engine.Card

	for _, p := range r.Round.Players {
		if p.ID == id {
			cards = p.Cards
		}
	}

	if len(cards) != 3 {
		return 0
	}

	var rest []engine.Card

	for _, c := range engine.NewDeck() {
		if c != cards[0] && c != cards[1] && c != cards[2] {
			rest = append(rest, c)
		}
	}

	const samples = 120

	score := 0.0

	for range samples {
		rand.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })

		switch c := engine.CompareHands(cards, rest[:3], r.Round.Variant); {
		case c > 0:
			score++
		case c == 0:
			score += 0.5
		}
	}

	return score / samples
}
