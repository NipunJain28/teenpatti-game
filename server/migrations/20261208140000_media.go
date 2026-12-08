package migrations

import "gofr.dev/pkg/gofr/migration"

// moveMediaOut drops file bytes from Postgres; avatars and voice notes now live in object storage.
func moveMediaOut() migration.Migrate {
	return migration.Migrate{
		UP: func(d migration.Datasource) error {
			stmts := []string{
				`UPDATE users SET avatar = jsonb_build_object('kind', 'character', 'character', 'c01', 'color', '#ffd166')
					WHERE avatar->>'kind' = 'upload'`,
				`DROP TABLE IF EXISTS avatar_images`,
				`DROP TABLE IF EXISTS voice_notes`,
				`ALTER TABLE chat_messages RENAME COLUMN voice_id TO media_url`,
				`UPDATE chat_messages SET media_url = '' WHERE kind = 'voice'`,
				`CREATE INDEX IF NOT EXISTS rooms_open_idx ON rooms (updated_at) WHERE status <> 'ended'`,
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
