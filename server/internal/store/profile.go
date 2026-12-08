package store

import (
	"context"
	"encoding/json"
	"time"

	"teenpatti/internal/room"
)

type Game struct {
	Room         string    `json:"room"`
	Title        string    `json:"title"`
	Home         string    `json:"home"`
	Date         time.Time `json:"date"`
	Net          int       `json:"net"`
	RoundsPlayed int       `json:"roundsPlayed"`
	RoundsWon    int       `json:"roundsWon"`
	Players      []string  `json:"players"`
	Live         bool      `json:"live"` // still running, so it can be rejoined
}

type Stats struct {
	Games        int `json:"games"`
	RoundsPlayed int `json:"roundsPlayed"`
	RoundsWon    int `json:"roundsWon"`
	TotalNet     int `json:"totalNet"`
	BiggestWin   int `json:"biggestWin"`
	BestHand     int `json:"bestHand"`
}

type LeaderRow struct {
	UserID    string      `json:"userId"`
	Name      string      `json:"name"`
	Avatar    room.Avatar `json:"avatar"`
	Games     int         `json:"games"`
	RoundsWon int         `json:"roundsWon"`
	TotalNet  int         `json:"totalNet"`
}

// Games lists the user's games, newest first; ended games where they played no round are left out.
func (p *Postgres) Games(ctx context.Context, userID string, offset, limit int) ([]Game, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT rp.room_code, rp.title, rp.home, rp.joined_at, rp.net, rp.rounds_played, rp.rounds_won,
			(SELECT COALESCE(json_agg(u.name ORDER BY u.name), '[]')::text FROM room_players o JOIN users u ON u.id = o.user_id
			 WHERE o.room_code = rp.room_code),
			COALESCE(r.status <> 'ended', false)
		FROM room_players rp LEFT JOIN rooms r ON r.code = rp.room_code WHERE rp.user_id = $1 AND (rp.rounds_played > 0 OR COALESCE(r.status <> 'ended', false))
		ORDER BY rp.joined_at DESC, rp.room_code LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Game{}

	for rows.Next() {
		var n Game

		var players string
		if err := rows.Scan(&n.Room, &n.Title, &n.Home, &n.Date, &n.Net, &n.RoundsPlayed, &n.RoundsWon, &players, &n.Live); err != nil {
			return nil, err
		}

		_ = json.Unmarshal([]byte(players), &n.Players)
		out = append(out, n)
	}

	return out, rows.Err()
}

func (p *Postgres) Stats(ctx context.Context, userID string) (Stats, error) {
	var s Stats

	err := p.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(rounds_played), 0), COALESCE(SUM(rounds_won), 0),
			COALESCE(SUM(net), 0), COALESCE(MAX(biggest_win), 0), COALESCE(MAX(best_hand), 0)
		FROM room_players WHERE user_id = $1 AND rounds_played > 0`, userID).
		Scan(&s.Games, &s.RoundsPlayed, &s.RoundsWon, &s.TotalNet, &s.BiggestWin, &s.BestHand)

	return s, err
}

// Leaderboard ranks the people the user has played with, over the games they played together.
func (p *Postgres) Leaderboard(ctx context.Context, userID string) ([]LeaderRow, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT u.id, u.name, u.avatar::text, COUNT(*), SUM(rp.rounds_won), SUM(rp.net)
		FROM room_players rp JOIN users u ON u.id = rp.user_id
		WHERE rp.rounds_played > 0 AND rp.room_code IN (SELECT room_code FROM room_players WHERE user_id = $1)
		GROUP BY u.id, u.name, u.avatar::text ORDER BY SUM(rp.net) DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []LeaderRow{}

	for rows.Next() {
		var l LeaderRow

		var avatar string
		if err := rows.Scan(&l.UserID, &l.Name, &avatar, &l.Games, &l.RoundsWon, &l.TotalNet); err != nil {
			return nil, err
		}

		_ = json.Unmarshal([]byte(avatar), &l.Avatar)
		out = append(out, l)
	}

	return out, rows.Err()
}
