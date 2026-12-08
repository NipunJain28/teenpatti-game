// Package room runs one Teen Patti room: members, homes, rounds, the Bank, chat and timers.
package room

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"teenpatti/internal/engine"
)

var Themes = []string{"Living Room", "Rooftop Terrace", "Farmhouse", "Diwali Night", "Classic Casino"}

var palette = []string{"#f2b84b", "#9ad1ff", "#c6f6a8", "#ffc2d1", "#e2c6ff", "#ffd8a8", "#a8f0e6", "#f5a3a3", "#c9d4ff", "#e8e59a"}

type Denom struct {
	Value int `json:"value"`
	Count int `json:"count"`
}

type Config struct {
	Denoms           []Denom `json:"denoms"`
	Boot             int     `json:"boot"`
	PotLimit         int     `json:"potLimit"`
	LoanLimit        int     `json:"loanLimit"`
	AutoApproveLoans bool    `json:"autoApproveLoans"`
	VariantMode      string  `json:"variantMode"` // classic | ak47 | muflis | dealer
	TurnSeconds      int     `json:"turnSeconds"` // 0 = no timer
	SeenCanShowBlind bool    `json:"seenCanShowBlind"`
}

// CoinValues are the only chip denominations, like a real Teen Patti set.
var CoinValues = []int{1, 5, 10, 20, 50, 100}

func DefaultConfig() Config {
	return Config{
		Denoms: []Denom{{1, 10}, {5, 5}, {10, 5}}, Boot: 5, PotLimit: 1000, LoanLimit: 200,
		VariantMode: "classic", TurnSeconds: 30,
	}
}

func (c Config) BuyIn() int {
	total := 0
	for _, d := range c.Denoms {
		total += d.Value * d.Count
	}

	return total
}

func (c Config) Validate() error {
	switch {
	case c.Boot < 1:
		return errors.New("boot must be at least 1")
	case c.PotLimit < c.Boot*2:
		return errors.New("pot limit must be at least twice the boot")
	case c.LoanLimit < 0 || c.TurnSeconds < 0:
		return errors.New("limits cannot be negative")
	case c.BuyIn() < c.Boot:
		return errors.New("starting coins must cover at least one boot")
	}

	seen := map[int]bool{}

	for _, d := range c.Denoms {
		if !slices.Contains(CoinValues, d.Value) || seen[d.Value] {
			return errors.New("coins come in 1, 5, 10, 20, 50 and 100, once each")
		}

		if d.Count < 0 || d.Count > 99 {
			return errors.New("up to 99 of each coin")
		}

		seen[d.Value] = true
	}

	switch c.VariantMode {
	case "classic", "ak47", "muflis", "dealer":
		return nil
	}

	return errors.New("unknown variant")
}

// Avatar is a picked character (with colour), the Google photo, or an uploaded image.
type Avatar struct {
	Kind      string `json:"kind"` // character | google | upload
	Character string `json:"character,omitempty"`
	Color     string `json:"color,omitempty"`
	URL       string `json:"url,omitempty"`
}

// User is the signed-in account joining a room.
type User struct {
	ID     string
	Name   string
	Avatar Avatar
}

// Member is a user's seat in one room; ID is the user ID.
type Member struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Avatar       Avatar    `json:"avatar"`
	Color        string    `json:"color"`
	Balance      int       `json:"balance"`
	BuyIn        int       `json:"buyIn"`
	BankLoan     int       `json:"bankLoan"`
	SittingOut   bool      `json:"sittingOut"`
	JoinedAt     time.Time `json:"joinedAt"`
	RoundsPlayed int       `json:"roundsPlayed"`
	RoundsWon    int       `json:"roundsWon"`
	BiggestWin   int       `json:"biggestWin"`
	BestHand     int       `json:"bestHand"` // engine.Category, 0 = none yet
	Bot          bool      `json:"bot,omitempty"`
	Left         bool      `json:"left,omitempty"` // left the game; kept for the Bank and settlement
	connected    int
}

// PlayerRow is one user's result for one room, kept current for profiles and leaderboards.
type PlayerRow struct {
	Room, UserID, Title, Home                     string
	JoinedAt                                      time.Time
	BuyIn, Balance, BankLoan, FriendDebt, Net     int
	RoundsPlayed, RoundsWon, BiggestWin, BestHand int
}

type Snapshot struct {
	Code    string
	Status  string
	JSON    string
	Players []PlayerRow
}

type Home struct {
	Name  string `json:"name"`
	Theme string `json:"theme"`
}

type LoanRequest struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // bank | friend
	From   string `json:"from"` // borrower
	Lender string `json:"lender,omitempty"`
	Amount int    `json:"amount"`
	Status string `json:"status"` // pending | approved | rejected
}

type ChatMsg struct {
	ID   string    `json:"id"`
	Kind string    `json:"kind"` // text | voice | system
	From string    `json:"from,omitempty"`
	Text string    `json:"text,omitempty"`
	URL  string    `json:"url,omitempty"`
	Secs float64   `json:"secs,omitempty"`
	Tag  string    `json:"tag,omitempty"` // "bank" = a Bank outcome everyone sees on the table
	At   time.Time `json:"at"`
}

type LedgerEntry struct {
	Room    string
	RoundNo int
	Member  string
	Kind    string
	Amount  int // + coins to the member, − coins from the member
	Ref     string
}

// Store persists rooms; the room keeps working in memory if a write fails.
type Store interface {
	SaveRoom(ctx context.Context, s Snapshot) error
	EndIdleRooms(ctx context.Context, before time.Time, skip []string) error
	LoadRoom(ctx context.Context, code string) (string, error)
	AddLedger(ctx context.Context, entries []LedgerEntry) error
	AddChat(ctx context.Context, rows []ChatRow) error
}

var ErrNotFound = errors.New("not found")

// Conn is one open socket of a member.
type Conn interface {
	Send(v any) error
}

// Out is every message the server sends.
type Out struct {
	T       string          `json:"t"`
	ID      string          `json:"id,omitempty"`
	You     string          `json:"you,omitempty"`
	Code    string          `json:"code,omitempty"`
	Room    *View           `json:"room,omitempty"`
	Msg     *ChatMsg        `json:"msg,omitempty"`
	History []ChatMsg       `json:"history,omitempty"`
	Events  []engine.Event  `json:"events,omitempty"`
	From    string          `json:"from,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Error   string          `json:"error,omitempty"`
	Reason  string          `json:"reason,omitempty"`
}

// In is every message a client sends.
type In struct {
	T       string          `json:"t"`
	ID      string          `json:"id"`
	Code    string          `json:"code"`
	Name    string          `json:"name"`
	Token   string          `json:"token"`
	Title   string          `json:"title"`
	Act     string          `json:"act"`
	Pay     bool            `json:"pay"`
	Raise   bool            `json:"raise"`
	Accept  bool            `json:"accept"`
	Config  *Config         `json:"config"`
	Home    string          `json:"home"`
	Theme   string          `json:"theme"`
	Variant string          `json:"variant"`
	Amount  int             `json:"amount"`
	To      string          `json:"to"`
	Lender  string          `json:"lender"`
	ReqID   string          `json:"reqId"`
	Approve bool            `json:"approve"`
	Text    string          `json:"text"`
	Audio   string          `json:"audio"` // base64
	Mime    string          `json:"mime"`
	Secs    float64         `json:"secs"`
	Order   []string        `json:"order"`
	Data    json.RawMessage `json:"data"`
}

type MemberView struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Avatar     Avatar `json:"avatar"`
	Color      string `json:"color"`
	Connected  bool   `json:"connected"`
	Balance    int    `json:"balance"`
	BuyIn      int    `json:"buyIn"`
	BankLoan   int    `json:"bankLoan"`
	FriendDebt int    `json:"friendDebt"`
	Net        int    `json:"net"`
	SittingOut bool   `json:"sittingOut"`
	Bot        bool   `json:"bot,omitempty"`
	Left       bool   `json:"left,omitempty"`
}

type Debt struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Amount int    `json:"amount"`
}

type View struct {
	Code          string            `json:"code"`
	Title         string            `json:"title"`
	AdminID       string            `json:"adminId"`
	Status        string            `json:"status"`
	Home          string            `json:"home"`
	Theme         string            `json:"theme"`
	Homes         []Home            `json:"homes"`
	Config        Config            `json:"config"`
	Members       []MemberView      `json:"members"`
	RoundNo       int               `json:"roundNo"`
	DealerID      string            `json:"dealerId"`
	NextVariant   engine.Variant    `json:"nextVariant"`
	Round         *engine.RoundView `json:"round"`
	Deadline      int64             `json:"deadline"` // unix ms; 0 = no timer
	Loans         []LoanRequest     `json:"loans"`
	Debts         []Debt            `json:"debts"`
	Settlement    []engine.Payment  `json:"settlement"`
	EndAfterRound bool              `json:"endAfterRound,omitempty"`
	EndedAt       time.Time         `json:"endedAt,omitzero"`
}
