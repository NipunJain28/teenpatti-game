// Package engine holds the pure Teen Patti rules: cards, hand ranking, betting and settlement.
package engine

import (
	"fmt"
	"strconv"
	"strings"
)

// Card ranks run 2..14 (11=J, 12=Q, 13=K, 14=A); suits are "s", "h", "d", "c".
type Card struct {
	Rank int    `json:"rank"`
	Suit string `json:"suit"`
}

var Suits = []string{"s", "h", "d", "c"}

// Rng returns an integer in [0, n). The server passes a crypto-backed source.
type Rng func(n int) int

func NewDeck() []Card {
	deck := make([]Card, 0, 52)
	for _, s := range Suits {
		for r := 2; r <= 14; r++ {
			deck = append(deck, Card{Rank: r, Suit: s})
		}
	}

	return deck
}

// Shuffle is Fisher–Yates over a copy.
func Shuffle(cards []Card, rng Rng) []Card {
	a := append([]Card(nil), cards...)
	for i := len(a) - 1; i > 0; i-- {
		j := rng(i + 1)
		a[i], a[j] = a[j], a[i]
	}

	return a
}

var rankNames = map[string]int{"A": 14, "K": 13, "Q": 12, "J": 11, "T": 10}

// ParseCard reads "AS", "10h", "Qd" — used by tests.
func ParseCard(s string) (Card, error) {
	if len(s) < 2 {
		return Card{}, fmt.Errorf("bad card %q", s)
	}

	suit := strings.ToLower(s[len(s)-1:])
	r := strings.ToUpper(s[:len(s)-1])

	rank, ok := rankNames[r]
	if !ok {
		n, err := strconv.Atoi(r)
		if err != nil {
			return Card{}, fmt.Errorf("bad card %q", s)
		}

		rank = n
	}

	if rank < 2 || rank > 14 || !strings.Contains("shdc", suit) {
		return Card{}, fmt.Errorf("bad card %q", s)
	}

	return Card{Rank: rank, Suit: suit}, nil
}

// MustHand parses "AS KS QS" and panics on bad input — tests only.
func MustHand(s string) []Card {
	parts := strings.Fields(s)
	out := make([]Card, 0, len(parts))

	for _, p := range parts {
		c, err := ParseCard(p)
		if err != nil {
			panic(err)
		}

		out = append(out, c)
	}

	return out
}
