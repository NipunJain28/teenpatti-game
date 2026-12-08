package engine

import "testing"

func sign(n int) int {
	switch {
	case n > 0:
		return 1
	case n < 0:
		return -1
	}

	return 0
}

func TestClassicCategories(t *testing.T) {
	tests := []struct {
		hand string
		want Category
	}{
		{"AS AH AD", Trail},
		{"QH KH AH", PureSequence},
		{"AS 2S 3S", PureSequence},
		{"4C 5D 6H", Sequence},
		{"AS 2D 3H", Sequence},
		{"2H 9H KH", Color},
		{"9C 9D 2H", Pair},
		{"2S 7D KH", HighCard},
		{"KS AD 2H", HighCard}, // K-A-2 does not wrap
	}

	for _, tc := range tests {
		if got := EvaluateClassic(MustHand(tc.hand)).Category; got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.hand, got, tc.want)
		}
	}
}

func TestCompareHands(t *testing.T) {
	tests := []struct {
		a, b string
		v    Variant
		want int
	}{
		{"2S 2H 2D", "AS KS QS", Classic, 1}, // lowest trail beats top pure sequence
		{"AS AH AD", "KS KH KD", Classic, 1},
		{"AS 2S 3S", "KH QH JH", Classic, 1}, // A-2-3 is the second-best run
		{"AS KS QS", "AH 2H 3H", Classic, 1}, // A-K-Q is the best run
		{"2S 3S 4S", "AH KD QC", Classic, 1}, // pure sequence beats any sequence
		{"4C 3D 2H", "AC 2D 3H", Classic, -1},
		{"2H 3H 5H", "AS KD QC", Classic, -1}, // color < sequence
		{"AH 4H 2H", "AD KS KD", Classic, 1},  // color > pair
		{"KH KS 2D", "QH QS AD", Classic, 1},
		{"KH KS 3D", "KD KC 2H", Classic, 1}, // same pair: kicker decides
		{"AS JD 9C", "AH JC 8D", Classic, 1},
		{"AS JD 9C", "AH JC 9D", Classic, 0}, // suits never break ties
		{"AS KS QS", "AH KH QH", Classic, 0},
		{"2S 3D 5H", "AS AH AD", Muflis, 1}, // lowest wins
		{"2S 3D 5H", "2C 3H 6D", Muflis, 1},
		{"AS KS QS", "2H 3D 5C", Muflis, -1},
		{"2S 3D 5H", "2C 3H 6D", AK47, -1}, // no wilds: plays like classic
		{"9S 9D 4C", "QS QD QC", AK47, -1}, // wild makes 999 < QQQ
		{"AS KD 7C", "QS QD QC", AK47, 1},  // three wilds = AAA
	}

	for _, tc := range tests {
		if got := sign(CompareHands(MustHand(tc.a), MustHand(tc.b), tc.v)); got != tc.want {
			t.Errorf("%s vs %s (%s): got %d, want %d", tc.a, tc.b, tc.v, got, tc.want)
		}
	}
}

func TestAK47(t *testing.T) {
	tests := []struct {
		hand string
		want Category
		top  int
	}{
		{"AS KD 7C", Trail, 14},
		{"4S 7D 9C", Trail, 9},
		{"QS JS 7D", PureSequence, 13}, // wild becomes K♠: K-Q-J
		{"9S 9D 4C", Trail, 9},
		{"2S 9D KC", Pair, 9},
	}

	for _, tc := range tests {
		v := EvaluateAK47(MustHand(tc.hand))
		if v.Category != tc.want || v.Tiebreak[0] != tc.top {
			t.Errorf("%s: got %v %v, want %v %d", tc.hand, v.Category, v.Tiebreak, tc.want, tc.top)
		}
	}
}
