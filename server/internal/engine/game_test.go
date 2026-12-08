package engine

import (
	"errors"
	"math/rand/v2"
	"testing"
)

var cfg = Config{Boot: 5, PotLimit: 1000}

func seeded(seed uint64) Rng {
	r := rand.New(rand.NewPCG(seed, seed))
	return func(n int) int { return r.IntN(n) }
}

// table starts a round for players a,b,c… with 100 coins each, all boots paid, and the given hands.
func table(t *testing.T, c Config, hands ...string) *Round {
	t.Helper()

	ids := []string{"a", "b", "c", "d", "e", "f", "g"}[:len(hands)]
	seats := make([]Seat, len(ids))

	for i, id := range ids {
		seats[i] = Seat{ID: id, Balance: 100}
	}

	// Dealer is the last seat, so "a" acts first.
	r, err := StartRound(seats, len(ids)-1, Classic, c, seeded(1))
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range ids {
		r = must(t, r, Action{Type: ActBoot, Player: id, Pay: true})
	}

	for i, h := range hands {
		r.Players[i].Cards = MustHand(h)
	}

	return r
}

func must(t *testing.T, r *Round, a Action) *Round {
	t.Helper()

	next, _, err := Apply(r, a)
	if err != nil {
		t.Fatalf("%+v: %v", a, err)
	}

	return next
}

func code(err error) string {
	var re *RuleError
	if errors.As(err, &re) {
		return re.Code
	}

	return ""
}

func TestBootDealsAndFirstTurnIsLeftOfDealer(t *testing.T) {
	r := table(t, cfg, "2S 3D 5H", "2C 3H 6D", "4S 8D 9C")
	if r.Phase != PhaseBetting || r.Pot != 15 || r.Players[r.Turn].ID != "a" {
		t.Fatalf("phase %s pot %d turn %d", r.Phase, r.Pot, r.Turn)
	}

	for _, p := range r.Players {
		if len(p.Cards) != 3 || p.Balance != 95 {
			t.Fatalf("player %s: %d cards, balance %d", p.ID, len(p.Cards), p.Balance)
		}
	}
}

func TestSkippingBootSitsOut(t *testing.T) {
	r, _ := StartRound([]Seat{{"a", 100}, {"b", 100}, {"c", 100}}, 2, Classic, cfg, seeded(2))
	r = must(t, r, Action{Type: ActBoot, Player: "a", Pay: true})
	r = must(t, r, Action{Type: ActBoot, Player: "b", Pay: false})
	r = must(t, r, Action{Type: ActBoot, Player: "c", Pay: true})

	if r.Players[1].Status != StatusSitOut || len(r.Players[1].Cards) != 0 || r.Phase != PhaseBetting {
		t.Fatalf("b should sit out; got %+v phase %s", r.Players[1], r.Phase)
	}
}

func TestTooFewBootsRefunds(t *testing.T) {
	r, _ := StartRound([]Seat{{"a", 100}, {"b", 100}}, 1, Classic, cfg, seeded(3))
	r = must(t, r, Action{Type: ActBoot, Player: "a", Pay: true})
	r = must(t, r, Action{Type: ActBoot, Player: "b", Pay: false})

	if r.Phase != PhaseEnded || r.Players[0].Balance != 100 || r.Result.Reason != EndTooFew {
		t.Fatalf("expected refund; got %+v", r.Players[0])
	}
}

func TestBootNeedsCoins(t *testing.T) {
	r, _ := StartRound([]Seat{{"a", 3}, {"b", 100}}, 1, Classic, cfg, seeded(4))
	if _, _, err := Apply(r, Action{Type: ActBoot, Player: "a", Pay: true}); code(err) != "insufficient" {
		t.Fatalf("want insufficient, got %v", err)
	}
}

func TestBlindAndSeenChaalAmounts(t *testing.T) {
	r := table(t, cfg, "2S 3D 5H", "2C 3H 6D", "4S 8D 9C")
	if l := r.Legal("a"); l.Chaal != 5 || l.Raise != 10 {
		t.Fatalf("blind: %+v", l)
	}

	r = must(t, r, Action{Type: ActSee, Player: "a"})
	if l := r.Legal("a"); l.Chaal != 10 || l.Raise != 20 {
		t.Fatalf("seen: %+v", l)
	}

	r = must(t, r, Action{Type: ActChaal, Player: "a", Raise: true}) // seen raise: pays 20, stake 5→10
	if r.Stake != 10 || r.Players[0].Balance != 75 {
		t.Fatalf("stake %d balance %d", r.Stake, r.Players[0].Balance)
	}

	if l := r.Legal("b"); l.Chaal != 10 || l.Raise != 20 { // b is blind: 1× / 2× the new stake
		t.Fatalf("b blind after raise: %+v", l)
	}
}

func TestNoBlindCapAndNoChaalCap(t *testing.T) {
	r := table(t, Config{Boot: 5, PotLimit: 1 << 30}, "2S 3D 5H", "2C 3H 6D")
	for range 12 { // blind raises keep doubling; nothing stops them but the pot limit
		id := r.Players[r.Turn].ID
		r.Players[r.Turn].Balance = 1 << 20
		r = must(t, r, Action{Type: ActChaal, Player: id, Raise: true})
	}

	if r.Stake != 5<<12 || r.Players[0].Seen || r.Players[1].Seen {
		t.Fatalf("stake %d", r.Stake)
	}
}

func TestOutOfTurnAndNotEnoughCoins(t *testing.T) {
	r := table(t, cfg, "2S 3D 5H", "2C 3H 6D", "4S 8D 9C")
	if _, _, err := Apply(r, Action{Type: ActChaal, Player: "b"}); code(err) != "turn" {
		t.Fatalf("want turn error, got %v", err)
	}

	r.Players[0].Balance = 2
	if _, _, err := Apply(r, Action{Type: ActChaal, Player: "a"}); code(err) != "insufficient" {
		t.Fatalf("want insufficient, got %v", err)
	}

	r = must(t, r, Action{Type: ActCredit, Player: "a", Amount: 50}) // a bank loan mid-turn
	r = must(t, r, Action{Type: ActChaal, Player: "a"})

	if r.Players[0].Balance != 47 {
		t.Fatalf("balance %d", r.Players[0].Balance)
	}
}

func TestPackLastStandingWins(t *testing.T) {
	r := table(t, cfg, "2S 3D 5H", "2C 3H 6D", "4S 8D 9C")
	r = must(t, r, Action{Type: ActPack, Player: "a"})
	r = must(t, r, Action{Type: ActPack, Player: "b"})

	if r.Phase != PhaseEnded || r.Result.Winners[0] != "c" || r.Players[2].Balance != 110 || len(r.Result.Hands) != 0 {
		t.Fatalf("result %+v", r.Result)
	}
}

func TestShowRules(t *testing.T) {
	// a (blind) asks b for a show; b holds the better hand.
	r := table(t, cfg, "2S 3D 5H", "AS AH AD")
	r = must(t, r, Action{Type: ActShow, Player: "a"})

	if r.Result.Winners[0] != "b" || r.Result.Reason != EndShow || r.Players[1].Balance != 95+15 {
		t.Fatalf("result %+v balance %d", r.Result, r.Players[1].Balance)
	}

	if r.ViewFor("a").Players[1].Cards == nil {
		t.Fatal("cards should be shown to everyone after a show")
	}

	// Tie: the player who asked loses.
	r = table(t, cfg, "AS KS QS", "AH KH QH")
	r = must(t, r, Action{Type: ActShow, Player: "a"})

	if r.Result.Winners[0] != "b" {
		t.Fatalf("tie should go against the asker: %+v", r.Result)
	}

	// Seen cannot ask blind for a show.
	r = table(t, cfg, "AS KS QS", "AH KH QH")
	r = must(t, r, Action{Type: ActSee, Player: "a"})

	if _, _, err := Apply(r, Action{Type: ActShow, Player: "a"}); code(err) != "show" {
		t.Fatalf("want show error, got %v", err)
	}

	// Show needs exactly two players.
	r = table(t, cfg, "2S 3D 5H", "2C 3H 6D", "4S 8D 9C")
	if _, _, err := Apply(r, Action{Type: ActShow, Player: "a"}); code(err) != "show" {
		t.Fatalf("want show error, got %v", err)
	}
}

func TestSideShow(t *testing.T) {
	r := table(t, cfg, "AS AH AD", "2C 3H 6D", "KS QS JS")
	for _, id := range []string{"a", "b", "c"} {
		r = must(t, r, Action{Type: ActSee, Player: id})
	}

	r = must(t, r, Action{Type: ActChaal, Player: "a"})
	r = must(t, r, Action{Type: ActChaal, Player: "b"})

	// c asks b (previous player) for a side show.
	r = must(t, r, Action{Type: ActSideShow, Player: "c"})
	if r.Phase != PhaseSideShow || r.Legal("b").ReplySideShowFor != "c" {
		t.Fatalf("phase %s", r.Phase)
	}

	if r.ViewFor("a").Players[2].Cards != nil {
		t.Fatal("a must not see c's cards before a reveal")
	}

	r = must(t, r, Action{Type: ActSideShowReply, Player: "b", Accept: true})
	if r.Players[1].Status != StatusPacked || r.Phase != PhaseBetting || r.Players[r.Turn].ID != "a" {
		t.Fatalf("b should lose and a should act: %+v turn %d", r.Players[1], r.Turn)
	}

	if r.ViewFor("c").Players[1].Cards == nil || r.ViewFor("a").Players[1].Cards != nil {
		t.Fatal("side-show cards are shown only to the two players")
	}
}

func TestSideShowNeedsSeenPrevious(t *testing.T) {
	r := table(t, cfg, "AS AH AD", "2C 3H 6D", "KS QS JS")
	r = must(t, r, Action{Type: ActChaal, Player: "a"})
	r = must(t, r, Action{Type: ActSee, Player: "b"})

	if _, _, err := Apply(r, Action{Type: ActSideShow, Player: "b"}); code(err) != "sideshow" {
		t.Fatalf("a is blind, side show must be refused: %v", err)
	}
}

func TestSideShowDeniedAndTie(t *testing.T) {
	r := table(t, cfg, "AS AH AD", "2C 3H 6D", "2D 3S 6H")
	for _, id := range []string{"a", "b", "c"} {
		r = must(t, r, Action{Type: ActSee, Player: id})
	}

	r = must(t, r, Action{Type: ActChaal, Player: "a"})
	r = must(t, r, Action{Type: ActSideShow, Player: "b"})
	r = must(t, r, Action{Type: ActSideShowReply, Player: "a", Accept: false})

	if r.Players[r.Turn].ID != "c" || len(r.Active()) != 3 {
		t.Fatalf("deny should pass the turn to c")
	}

	r = must(t, r, Action{Type: ActSideShow, Player: "c"}) // c asks b; equal hands
	r = must(t, r, Action{Type: ActSideShowReply, Player: "b", Accept: true})

	if r.Players[2].Status != StatusPacked {
		t.Fatal("on a side-show tie the asker packs")
	}
}

func TestPotLimitCutsBetAndForcesShow(t *testing.T) {
	r := table(t, Config{Boot: 5, PotLimit: 22}, "2S 3D 5H", "AS AH AD", "KS QS JS")
	r = must(t, r, Action{Type: ActChaal, Player: "a"}) // pot 15 → 20
	if l := r.Legal("b"); l.Chaal != 2 {
		t.Fatalf("bet should be cut to the limit: %+v", l)
	}

	r = must(t, r, Action{Type: ActChaal, Player: "b"})
	if r.Phase != PhaseEnded || r.Result.Reason != EndPotLimit || r.Result.Winners[0] != "b" || len(r.Result.Hands) != 3 {
		t.Fatalf("result %+v", r.Result)
	}
}

func TestPotLimitSplitsTies(t *testing.T) {
	r := table(t, Config{Boot: 5, PotLimit: 21}, "AS KS QS", "AH KH QH", "2C 3H 6D")
	r = must(t, r, Action{Type: ActChaal, Player: "a"}) // pot 20
	r = must(t, r, Action{Type: ActChaal, Player: "b"}) // cut to 1 → 21

	if r.Result.Payouts["a"]+r.Result.Payouts["b"] != 21 || r.Result.Payouts["a"] != 11 {
		t.Fatalf("payouts %+v", r.Result.Payouts)
	}
}

func TestBlindCannotSeeOwnCards(t *testing.T) {
	r := table(t, cfg, "2S 3D 5H", "2C 3H 6D")
	if r.ViewFor("a").Players[0].Cards != nil {
		t.Fatal("blind player must not see own cards")
	}

	r = must(t, r, Action{Type: ActSee, Player: "a"})
	if r.ViewFor("a").Players[0].Cards == nil || r.ViewFor("b").Players[0].Cards != nil {
		t.Fatal("seen cards are private")
	}
}

func TestApplyDoesNotMutateInput(t *testing.T) {
	r := table(t, cfg, "2S 3D 5H", "2C 3H 6D")
	pot := r.Pot
	_ = must(t, r, Action{Type: ActChaal, Player: "a"})

	if r.Pot != pot || r.Players[0].Balance != 95 {
		t.Fatal("Apply changed its input")
	}
}

// Random play never creates or destroys coins and always ends.
func TestRandomPlayConservesCoins(t *testing.T) {
	for seed := range uint64(500) {
		rng := rand.New(rand.NewPCG(seed, 99))
		n := 2 + rng.IntN(6)
		seats := make([]Seat, n)
		total := 0

		for i := range seats {
			seats[i] = Seat{ID: string(rune('a' + i)), Balance: rng.IntN(300)}
			total += seats[i].Balance
		}

		r, _ := StartRound(seats, rng.IntN(n), []Variant{Classic, AK47, Muflis}[rng.IntN(3)],
			Config{Boot: 5, PotLimit: 50 + rng.IntN(1000)}, seeded(seed))

		for steps := 0; r.Phase != PhaseEnded; steps++ {
			if steps > 5000 {
				t.Fatalf("seed %d: round did not end", seed)
			}

			p := r.Players[rng.IntN(n)]
			acts := []Action{
				{Type: ActBoot, Player: p.ID, Pay: rng.IntN(4) > 0},
				{Type: ActSee, Player: p.ID},
				{Type: ActChaal, Player: p.ID, Raise: rng.IntN(3) == 0},
				{Type: ActPack, Player: p.ID},
				{Type: ActSideShow, Player: p.ID},
				{Type: ActSideShowReply, Player: p.ID, Accept: rng.IntN(2) == 0},
				{Type: ActShow, Player: p.ID},
			}
			a := acts[rng.IntN(len(acts))]

			if a.Type == ActPack && rng.IntN(4) > 0 {
				continue // keep rounds long enough to hit the pot limit sometimes
			}

			if next, _, err := Apply(r, a); err == nil {
				r = next
			}

			sum := r.Pot
			for _, x := range r.Players {
				sum += x.Balance
				if x.Balance < 0 {
					t.Fatalf("seed %d: negative balance", seed)
				}
			}

			if sum != total {
				t.Fatalf("seed %d: coins %d != %d after %+v", seed, sum, total, a)
			}

			if r.Phase == PhaseBetting && r.Pot > r.Config.PotLimit {
				t.Fatalf("seed %d: pot %d over limit", seed, r.Pot)
			}
		}
	}
}

func TestSettleUp(t *testing.T) {
	nets := []Net{{"you", 55}, {"ankit", 125}, {"ram", -125}, {"kiran", -45}, {"priya", 65}, {"sahil", -75}}
	pays := SettleUp(nets)
	got := map[string]int{}

	for _, p := range pays {
		got[p.From] -= p.Amount
		got[p.To] += p.Amount
	}

	for _, n := range nets {
		if got[n.ID] != n.Net {
			t.Fatalf("%s: settled %d, net %d", n.ID, got[n.ID], n.Net)
		}
	}

	if len(pays) > len(nets)-1 {
		t.Fatalf("too many payments: %d", len(pays))
	}
}
