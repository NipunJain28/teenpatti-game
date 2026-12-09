package migrations

import "gofr.dev/pkg/gofr/migration"

// dropSystemChat removes game-feed lines; they are kept in the room snapshot instead.
func dropSystemChat() migration.Migrate {
	return migration.Migrate{
		UP: func(d migration.Datasource) error {
			_, err := d.SQL.Exec(`DELETE FROM chat_messages WHERE kind = 'system'`)
			return err
		},
	}
}
