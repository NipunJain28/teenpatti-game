// Package store persists rooms, the money record and chat in Postgres.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"teenpatti/internal/room"
)

// DB is the slice of GoFr's SQL datasource the store uses.
type DB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type Postgres struct{ db DB }

func New(db DB) *Postgres { return &Postgres{db: db} }

// EndIdleRooms ends unfinished games last saved before the cutoff, except rooms still live in memory.
func (p *Postgres) EndIdleRooms(ctx context.Context, before time.Time, skip []string) error {
	_, err := p.db.ExecContext(ctx, `UPDATE rooms SET status = 'ended', state = jsonb_set(state, '{status}', '"ended"'), updated_at = now()
		WHERE status <> 'ended' AND updated_at < $1 AND NOT (code = ANY(string_to_array($2, ',')))`, before, strings.Join(skip, ","))

	return err
}

// SaveRoom writes the room snapshot and each player's current result in one round trip.
func (p *Postgres) SaveRoom(ctx context.Context, s room.Snapshot) error {
	q := strings.Builder{}
	q.WriteString(`WITH r AS (INSERT INTO rooms (code, status, state) VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (code) DO UPDATE SET status = EXCLUDED.status, state = EXCLUDED.state, updated_at = now() RETURNING code)`)

	args := []any{s.Code, s.Status, s.JSON}

	if len(s.Players) > 0 {
		q.WriteString(`, p AS (INSERT INTO room_players (room_code, user_id, title, home, joined_at, buy_in, balance, bank_loan,
			friend_debt, net, rounds_played, rounds_won, biggest_win, best_hand) VALUES `)

		for i, pl := range s.Players {
			if i > 0 {
				q.WriteString(",")
			}

			n := len(args)
			fmt.Fprintf(&q, "($%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d,$%d)",
				n+1, n+2, n+3, n+4, n+5, n+6, n+7, n+8, n+9, n+10, n+11, n+12, n+13, n+14)
			args = append(args, pl.Room, pl.UserID, pl.Title, pl.Home, pl.JoinedAt, pl.BuyIn, pl.Balance, pl.BankLoan,
				pl.FriendDebt, pl.Net, pl.RoundsPlayed, pl.RoundsWon, pl.BiggestWin, pl.BestHand)
		}

		q.WriteString(` ON CONFLICT (room_code, user_id) DO UPDATE SET title = EXCLUDED.title, home = EXCLUDED.home,
			buy_in = EXCLUDED.buy_in, balance = EXCLUDED.balance, bank_loan = EXCLUDED.bank_loan, friend_debt = EXCLUDED.friend_debt,
			net = EXCLUDED.net, rounds_played = EXCLUDED.rounds_played, rounds_won = EXCLUDED.rounds_won,
			biggest_win = EXCLUDED.biggest_win, best_hand = EXCLUDED.best_hand, updated_at = now() RETURNING 1)`)
	}

	q.WriteString(` SELECT 1`)

	_, err := p.db.ExecContext(ctx, q.String(), args...)

	return err
}

func (p *Postgres) LoadRoom(ctx context.Context, code string) (string, error) {
	var snap string

	err := p.db.QueryRowContext(ctx, `SELECT state::text FROM rooms WHERE code = $1`, code).Scan(&snap)
	if errors.Is(err, sql.ErrNoRows) {
		return "", room.ErrNotFound
	}

	return snap, err
}

// AddLedger inserts a batch of money rows in one statement.
func (p *Postgres) AddLedger(ctx context.Context, entries []room.LedgerEntry) error {
	return p.batch(ctx, `INSERT INTO ledger (room_code, round_no, member_id, kind, amount, ref) VALUES `, 6, len(entries),
		func(i int) []any {
			e := entries[i]
			return []any{e.Room, e.RoundNo, e.Member, e.Kind, e.Amount, e.Ref}
		}, "")
}

func (p *Postgres) AddChat(ctx context.Context, rows []room.ChatRow) error {
	return p.batch(ctx, `INSERT INTO chat_messages (id, room_code, member_id, kind, body, media_url, created_at) VALUES `, 7, len(rows),
		func(i int) []any {
			m := rows[i].Msg
			return []any{m.ID, rows[i].Room, m.From, m.Kind, m.Text, m.URL, m.At}
		}, ` ON CONFLICT (id) DO NOTHING`)
}

// batch builds one multi-row INSERT; Postgres allows 65535 params, so rows are chunked.
func (p *Postgres) batch(ctx context.Context, head string, cols, n int, row func(int) []any, tail string) error {
	per := 65535 / cols

	for start := 0; start < n; start += per {
		end := min(n, start+per)
		q := strings.Builder{}
		q.WriteString(head)

		args := make([]any, 0, (end-start)*cols)

		for i := start; i < end; i++ {
			if i > start {
				q.WriteString(",")
			}

			q.WriteString("(")

			for c := range cols {
				if c > 0 {
					q.WriteString(",")
				}

				fmt.Fprintf(&q, "$%d", len(args)+c+1)
			}

			q.WriteString(")")
			args = append(args, row(i)...)
		}

		q.WriteString(tail)

		if _, err := p.db.ExecContext(ctx, q.String(), args...); err != nil {
			return err
		}
	}

	return nil
}
