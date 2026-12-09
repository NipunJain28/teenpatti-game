// Package migrations holds the Postgres schema, applied by GoFr on start.
package migrations

import "gofr.dev/pkg/gofr/migration"

func All() map[int64]migration.Migrate {
	return map[int64]migration.Migrate{
		20261208120000: createTables(),
		20261208130000: createUsers(),
		20261208140000: moveMediaOut(),
		20261209120000: dropSystemChat(),
	}
}
