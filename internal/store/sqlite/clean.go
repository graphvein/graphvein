package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
)

// cleanVersion is the user_version of a database file that holds no trace of
// the values schema version 7 masked (ADR 0122).
const cleanVersion = 1

// compactFrom is how many bytes of free pages make a compaction worth it.
const compactFrom = 16 << 20

// compact writes the database anew without its free pages. busy says that
// a reader still uses the file as it was.
func compact(ctx context.Context, db *sql.DB) (busy bool, err error) {
	if _, err := db.ExecContext(ctx, "VACUUM"); err != nil {
		return false, err
	}
	// Without WAL the row reports -1 frames and not busy.
	var readers, frames, done int
	if err := db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&readers, &frames, &done); err != nil {
		return false, err
	}
	return readers != 0, nil
}

// emptyDatabase reports a database without any table.
func emptyDatabase(ctx context.Context, db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&n)
	return n == 0, err
}

// cleanFreePages rebuilds a store an earlier version wrote, once. The
// migration removed the credentials from every row, but SQLite keeps the
// bytes of deleted and changed rows in free pages and in the unused part of
// pages; VACUUM writes a new file without them. A failure (no disk space, a
// reader that keeps the old file content in use) does not stop the caller:
// the mark is not set, so the next index run tries again.
func cleanFreePages(ctx context.Context, db *sql.DB, path string, fresh bool) {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version >= cleanVersion {
		return
	}
	if err := func() error {
		if !fresh {
			busy, err := compact(ctx, db)
			if err != nil {
				return err
			}
			if busy {
				return fmt.Errorf("another process is reading the store")
			}
		}
		_, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", cleanVersion))
		return err
	}(); err != nil {
		slog.Warn("The credentials were removed, but the index file couldn't be compacted, so traces may remain in it. The next graphvein index tries again.", "path", path, "error", err)
	}
}
