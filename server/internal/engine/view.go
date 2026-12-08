package engine

// Legal tells one player's UI which buttons to enable and what each costs.
type Legal struct {
	BootDue          int    `json:"bootDue"`
	CanSee           bool   `json:"canSee"`
	CanPack          bool   `json:"canPack"`
	MyTurn           bool   `json:"myTurn"`
	Chaal            int    `json:"chaal"`
	Raise            int    `json:"raise"`
	SideShow         int    `json:"sideShow"` // 0 = not allowed
	Show             int    `json:"show"`     // 0 = not allowed
	MinNeeded        int    `json:"minNeeded"`
	ReplySideShowFor string `json:"replySideShowFrom"`
}

func (r *Round) Legal(playerID string) Legal {
	i := r.index(playerID)
	if i < 0 || r.Phase == PhaseEnded {
		return Legal{}
	}

	p := r.Players[i]
	if r.Phase == PhaseBoot {
		if p.Status == StatusWaiting {
			return Legal{BootDue: r.Config.Boot, MinNeeded: r.Config.Boot}
		}

		return Legal{}
	}

	if p.Status != StatusActive {
		return Legal{}
	}

	out := Legal{CanSee: !p.Seen, CanPack: true}

	if r.Phase == PhaseSideShow {
		if r.SideShow != nil && r.SideShow.To == p.ID {
			out.ReplySideShowFor = r.SideShow.From
		}

		return out
	}

	if r.Turn != i {
		return out
	}

	chaal := r.cut(r.BetAmount(p, false))
	out.MyTurn, out.Chaal, out.Raise, out.MinNeeded = true, chaal, r.cut(r.BetAmount(p, true)), chaal

	act := r.activeIdx()
	if len(act) > 2 && p.Seen && r.Players[r.prevActive(i)].Seen {
		out.SideShow = chaal
	}

	if len(act) == 2 {
		oi := act[0]
		if oi == i {
			oi = act[1]
		}

		if r.Config.SeenCanShowBlind || !p.Seen || r.Players[oi].Seen {
			out.Show = chaal
		}
	}

	return out
}

type PlayerView struct {
	ID       string `json:"id"`
	Balance  int    `json:"balance"`
	Status   Status `json:"status"`
	Seen     bool   `json:"seen"`
	Invested int    `json:"invested"`
	Dealt    bool   `json:"dealt"`
	Cards    []Card `json:"cards"` // nil = face down
}

type RoundView struct {
	Phase    Phase        `json:"phase"`
	Variant  Variant      `json:"variant"`
	Dealer   string       `json:"dealer"`
	Turn     string       `json:"turn"`
	Stake    int          `json:"stake"`
	Pot      int          `json:"pot"`
	PotLimit int          `json:"potLimit"`
	Boot     int          `json:"boot"`
	Players  []PlayerView `json:"players"`
	SideShow *SideShow    `json:"sideShow"`
	Result   *Result      `json:"result"`
	Legal    Legal        `json:"legal"`
}

func (r *Round) canView(viewer string, target *Player) bool {
	if target.ID == viewer && target.Seen {
		return true
	}

	for _, rv := range r.Reveals {
		if !contains(rv.Players, target.ID) {
			continue
		}

		if rv.All || contains(rv.To, viewer) {
			return true
		}
	}

	return false
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}

	return false
}

// ViewFor is what one viewer may see: own cards once seen, others only when revealed to them.
func (r *Round) ViewFor(viewer string) RoundView {
	v := RoundView{
		Phase: r.Phase, Variant: r.Variant, Dealer: r.Players[r.Dealer].ID, Stake: r.Stake, Pot: r.Pot,
		PotLimit: r.Config.PotLimit, Boot: r.Config.Boot, SideShow: r.SideShow, Result: r.Result, Legal: r.Legal(viewer),
	}
	if r.Turn >= 0 {
		v.Turn = r.Players[r.Turn].ID
	}

	for _, p := range r.Players {
		pv := PlayerView{ID: p.ID, Balance: p.Balance, Status: p.Status, Seen: p.Seen, Invested: p.Invested, Dealt: len(p.Cards) == 3}
		if pv.Dealt && r.canView(viewer, p) {
			pv.Cards = p.Cards
		}

		v.Players = append(v.Players, pv)
	}

	return v
}
