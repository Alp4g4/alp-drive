package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// SQLite turns foreign keys off on every new connection, and the driver writes
// timestamps in a format SQLite's date functions cannot read: both are set here,
// for every connection of the pool.
const connectionOptions = "?_pragma=foreign_keys(1)&_time_format=sqlite"

func Open(ctx context.Context, path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+connectionOptions)
	if err != nil {
		return nil, fmt.Errorf("opening sqlite database %s: %w", path, err)
	}

	// sql.Open does not connect: ping, so a wrong path fails at start, not at the first request
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connecting to sqlite database %s: %w", path, err)
	}

	return db, nil
}
