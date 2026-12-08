package migrations

import "gofr.dev/pkg/gofr/migration"

func createUsers() migration.Migrate {
	return migration.Migrate{
		UP: func(d migration.Datasource) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS users (
					id TEXT PRIMARY KEY,
					email TEXT NOT NULL UNIQUE,
					name TEXT NOT NULL,
					password_hash TEXT,
					google_sub TEXT UNIQUE,
					google_picture TEXT NOT NULL DEFAULT '',
					avatar JSONB NOT NULL DEFAULT '{}',
					created_at TIMESTAMPTZ NOT NULL DEFAULT now()
				)`,
				`CREATE TABLE IF NOT EXISTS avatar_images (
					user_id TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
					mime TEXT NOT NULL,
					data BYTEA NOT NULL,
					updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
				)`,
				`CREATE TABLE IF NOT EXISTS room_players (
					room_code TEXT NOT NULL,
					user_id TEXT NOT NULL,
					title TEXT NOT NULL,
					home TEXT NOT NULL,
					joined_at TIMESTAMPTZ NOT NULL,
					buy_in INT NOT NULL,
					balance INT NOT NULL,
					bank_loan INT NOT NULL,
					friend_debt INT NOT NULL,
					net INT NOT NULL,
					rounds_played INT NOT NULL,
					rounds_won INT NOT NULL,
					biggest_win INT NOT NULL,
					best_hand INT NOT NULL,
					updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
					PRIMARY KEY (room_code, user_id)
				)`,
				`CREATE INDEX IF NOT EXISTS room_players_user_idx ON room_players (user_id, joined_at DESC)`,
			}

			for _, s := range stmts {
				if _, err := d.SQL.Exec(s); err != nil {
					return err
				}
			}

			return nil
		},
	}
}
