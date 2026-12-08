package engine

import "sort"

type Variant string

const (
	Classic Variant = "classic"
	AK47    Variant = "ak47"
	Muflis  Variant = "muflis"
)

func (v Variant) Valid() bool { return v == Classic || v == AK47 || v == Muflis }

type Category int

const (
	HighCard Category = iota + 1
	Pair
	Color
	Sequence
	PureSequence
	Trail
)

var categoryLabel = map[Category]string{
	HighCard: "High card", Pair: "Pair", Color: "Color",
	Sequence: "Sequence", PureSequence: "Pure sequence", Trail: "Trail",
}

func (c Category) String() string { return categoryLabel[c] }

type HandValue struct {
	Category Category
	Tiebreak []int
}

// sequenceValue: A-K-Q is the top run (15), A-2-3 second (14), then K-Q-J (13) down to 4-3-2 (4).
func sequenceValue(d []int) (int, bool) {
	switch {
	case d[0] == 14 && d[1] == 13 && d[2] == 12:
		return 15, true
	case d[0] == 14 && d[1] == 3 && d[2] == 2:
		return 14, true
	case d[0]-d[1] == 1 && d[1]-d[2] == 1:
		return d[0], true
	}

	return 0, false
}

func EvaluateClassic(cards []Card) HandValue {
	d := []int{cards[0].Rank, cards[1].Rank, cards[2].Rank}
	sort.Sort(sort.Reverse(sort.IntSlice(d)))

	flush := cards[0].Suit == cards[1].Suit && cards[1].Suit == cards[2].Suit
	seq, isSeq := sequenceValue(d)

	switch {
	case d[0] == d[1] && d[1] == d[2]:
		return HandValue{Trail, []int{d[0]}}
	case isSeq && flush:
		return HandValue{PureSequence, []int{seq}}
	case isSeq:
		return HandValue{Sequence, []int{seq}}
	case flush:
		return HandValue{Color, d}
	case d[0] == d[1]:
		return HandValue{Pair, []int{d[0], d[2]}}
	case d[1] == d[2]:
		return HandValue{Pair, []int{d[1], d[0]}}
	}

	return HandValue{HighCard, d}
}

func CompareValues(x, y HandValue) int {
	if x.Category != y.Category {
		return int(x.Category - y.Category)
	}

	for i := range max(len(x.Tiebreak), len(y.Tiebreak)) {
		a, b := 0, 0
		if i < len(x.Tiebreak) {
			a = x.Tiebreak[i]
		}

		if i < len(y.Tiebreak) {
			b = y.Tiebreak[i]
		}

		if a != b {
			return a - b
		}
	}

	return 0
}

func isAK47Wild(c Card) bool { return c.Rank == 14 || c.Rank == 13 || c.Rank == 4 || c.Rank == 7 }

// EvaluateAK47 treats every A, K, 4 and 7 as wild and picks the best hand they make.
func EvaluateAK47(cards []Card) HandValue {
	var fixed []Card

	for _, c := range cards {
		if !isAK47Wild(c) {
			fixed = append(fixed, c)
		}
	}

	switch 3 - len(fixed) {
	case 0:
		return EvaluateClassic(cards)
	case 3:
		return HandValue{Trail, []int{14}}
	case 2:
		return HandValue{Trail, []int{fixed[0].Rank}}
	}

	best := HandValue{}
	for _, sub := range NewDeck() {
		v := EvaluateClassic([]Card{fixed[0], fixed[1], sub})
		if best.Category == 0 || CompareValues(v, best) > 0 {
			best = v
		}
	}

	return best
}

func Evaluate(cards []Card, v Variant) HandValue {
	if v == AK47 {
		return EvaluateAK47(cards)
	}

	return EvaluateClassic(cards)
}

// CompareHands is > 0 when a beats b, < 0 when b wins, 0 on an exact tie. Muflis flips it.
func CompareHands(a, b []Card, v Variant) int {
	d := CompareValues(Evaluate(a, v), Evaluate(b, v))
	if v == Muflis {
		return -d
	}

	return d
}

func HandLabel(cards []Card, v Variant) string { return Evaluate(cards, v).Category.String() }
