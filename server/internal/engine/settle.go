package engine

import "sort"

type Standing struct {
	ID         string `json:"id"`
	Balance    int    `json:"balance"`
	BuyIn      int    `json:"buyIn"`
	BankLoan   int    `json:"bankLoan"`   // bank loans not yet repaid
	FriendDebt int    `json:"friendDebt"` // owed to friends minus owed by friends
}

// Net is what the player won (+) or lost (−) in this game; nets sum to 0 across a room.
func (s Standing) Net() int { return s.Balance - s.BuyIn - s.BankLoan - s.FriendDebt }

type Payment struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int    `json:"amount"`
}

type Net struct {
	ID  string
	Net int
}

// SettleUp matches the biggest debtor to the biggest creditor until all are square.
func SettleUp(nets []Net) []Payment {
	type bal struct {
		id   string
		left int
	}

	var debtors, creditors []*bal

	for _, n := range nets {
		switch {
		case n.Net < 0:
			debtors = append(debtors, &bal{n.ID, -n.Net})
		case n.Net > 0:
			creditors = append(creditors, &bal{n.ID, n.Net})
		}
	}

	var out []Payment

	for len(debtors) > 0 && len(creditors) > 0 {
		sort.SliceStable(debtors, func(a, b int) bool { return debtors[a].left > debtors[b].left })
		sort.SliceStable(creditors, func(a, b int) bool { return creditors[a].left > creditors[b].left })

		d, c := debtors[0], creditors[0]
		amt := min(d.left, c.left)
		out = append(out, Payment{From: d.id, To: c.id, Amount: amt})
		d.left -= amt
		c.left -= amt

		if d.left == 0 {
			debtors = debtors[1:]
		}

		if c.left == 0 {
			creditors = creditors[1:]
		}
	}

	return out
}
