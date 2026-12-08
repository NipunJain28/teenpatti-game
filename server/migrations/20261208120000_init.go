package migrations

import "gofr.dev/pkg/gofr/migration"

func createTables() migration.Migrate {
	return migration.Migrate{
		UP: func(d migration.Datasource) error {
			stmts := []string{
				`CREATE TABLE IF NOT EXISTS rooms (
					code TEXT PRIMARY KEY,
					status TEXT NOT NULL,
					state JSONB NOT NULL,
					created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
					updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
				)`,
				`CREATE TABLE IF NOT EXISTS ledger (
					id BIGSERIAL PRIMARY KEY,
					room_code TEXT NOT NULL,
					round_no INT NOT NULL,
					member_id TEXT NOT NULL,
					kind TEXT NOT NULL,
					amount INT NOT NULL,
					ref TEXT NOT NULL DEFAULT '',
					created_at TIMESTAMPTZ NOT NULL DEFAULT now()
				)`,
				`CREATE INDEX IF NOT EXISTS ledger_room_idx ON ledger (room_code, member_id)`,
				`CREATE TABLE IF NOT EXISTS chat_messages (
					id TEXT PRIMARY KEY,
					room_code TEXT NOT NULL,
					member_id TEXT NOT NULL DEFAULT '',
					kind TEXT NOT NULL,
					body TEXT NOT NULL DEFAULT '',
					voice_id TEXT NOT NULL DEFAULT '',
					created_at TIMESTAMPTZ NOT NULL
				)`,
				`CREATE INDEX IF NOT EXISTS chat_room_idx ON chat_messages (room_code, created_at)`,
				`CREATE TABLE IF NOT EXISTS voice_notes (
					id TEXT PRIMARY KEY,
					room_code TEXT NOT NULL,
					member_id TEXT NOT NULL,
					mime TEXT NOT NULL,
					secs DOUBLE PRECISION NOT NULL,
					data BYTEA NOT NULL,
					created_at TIMESTAMPTZ NOT NULL DEFAULT now()
				)`,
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
