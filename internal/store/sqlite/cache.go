package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlstore"
)

// The parse cache has a file of its own beside the index (ADR 0150): it is
// several times as large as the index, and only an index run reads it. The
// file holds nothing that can't be made again, so whatever is wrong with it
// (missing, damaged, of another format) is answered with an empty one, and
// deleting it costs the next run a parse of every file.

// CacheSuffix is added to the path of the index for its parse cache.
const CacheSuffix = "-cache"

// cacheFormat is the user_version of the cache files this version writes.
const cacheFormat = 1

// SQLite result codes of a damaged file (https://sqlite.org/rescode.html).
const (
	sqliteCorrupt = 11 // SQLITE_CORRUPT
	sqliteNotADB  = 26 // SQLITE_NOTADB
)

// CachePath is the parse cache of the index at p.
func CachePath(p string) string { return p + CacheSuffix }

// Files are the files that make up the index at p and its parse cache,
// without the index lock.
func Files(p string) []string {
	c := CachePath(p)
	return []string{p, p + "-wal", p + "-shm", c, c + "-wal", c + "-shm"}
}

// Size is the bytes of Files that exist.
func Size(p string) int64 {
	var n int64
	for _, f := range Files(p) {
		if info, err := os.Stat(f); err == nil {
			n += info.Size()
		}
	}
	return n
}

// RemoveCache deletes the parse cache of the index at p.
func RemoveCache(p string) error {
	var errs []error
	for _, f := range Files(p)[3:] {
		if err := removeFile(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// MoveCache takes the parse cache of the index at from along to the index at
// to, when both are on one disk; otherwise, or when anything fails, the cache
// is deleted. No process has either index open.
func MoveCache(from, to string) error {
	if info, err := os.Stat(CachePath(from) + "-wal"); err != nil || info.Size() == 0 {
		// The file is complete without its -wal.
		if err := os.Rename(CachePath(from), CachePath(to)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Debug("the parse cache stays behind", "error", err)
		}
	}
	return RemoveCache(from)
}

// errCacheFormat reports a cache file of another version of this format.
var errCacheFormat = errors.New("the parse cache has another format")

func damaged(err error) bool {
	var coded sqliteCoder
	if !errors.As(err, &coded) {
		return false
	}
	code := coded.Code() & 0xff
	return code == sqliteCorrupt || code == sqliteNotADB
}

// writerCache is the cache of a writer store, open as long as the store.
type writerCache struct {
	index string
	file  string
	db    *sql.DB
	wal   bool
	// spare marks a cache that lives as long as this store only.
	spare bool
	// lost is set once the cache was found damaged and closed.
	lost bool
}

// spareSuffix is added to CachePath for the cache of one run whose own file is
// damaged and can't be removed.
const spareSuffix = "-spare"

// removeFile is os.Remove; tests make it fail, as it does on Windows while
// another process has the file open.
var removeFile = os.Remove

// known are the caches this process found damaged and could not remove. The
// damage may show only deep in the file, so opening it again proves nothing.
var known struct {
	sync.Mutex
	damaged map[string]bool
}

func setDamaged(file string, damaged bool) {
	known.Lock()
	defer known.Unlock()
	if known.damaged == nil {
		known.damaged = map[string]bool{}
	}
	known.damaged[file] = damaged
}

func isDamaged(file string) bool {
	known.Lock()
	defer known.Unlock()
	return known.damaged[file]
}

// openWriterCache opens the cache of the index at p, creating it when it is
// missing and replacing it when it can't be used. When it can't be replaced
// either, the store works with an empty one of its own, which is removed when
// it closes.
func openWriterCache(ctx context.Context, p string) (*writerCache, error) {
	file := CachePath(p)
	var err error
	if isDamaged(file) {
		err = store.ErrCacheDamaged
	} else {
		var c *writerCache
		if c, err = openCacheFile(ctx, p, file); err == nil {
			return c, nil
		}
		if !damaged(err) && !errors.Is(err, errCacheFormat) {
			// A lock or a missing right says nothing against the file.
			return nil, fmt.Errorf("opening the parse cache %s: %w", file, err)
		}
	}
	if rerr := RemoveCache(p); rerr != nil {
		slog.Warn("the parse cache is unusable and can't be removed; this run parses every file and saves nothing for the next one", "path", file, "error", errors.Join(err, rerr))
		setDamaged(file, true)
		spare := file + spareSuffix
		removeSpare(spare)
		c, err := openCacheFile(ctx, p, spare)
		if err != nil {
			return nil, fmt.Errorf("opening the parse cache %s: %w", spare, err)
		}
		c.spare = true
		return c, nil
	}
	setDamaged(file, false)
	slog.Warn("the parse cache is unusable and was reset; this run parses every file", "path", file, "error", err)
	return openCacheFile(ctx, p, file)
}

func removeSpare(file string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		os.Remove(file + suffix)
	}
}

// cachePageSize is larger than SQLite's own 4096: a row holds the facts of a file,
// often more than 100 KB, and each page is a read and a write of its own.
const cachePageSize = 32768

// openCacheFile opens file as the cache of the index at p, creating it when it
// is missing. It tries again while another process creates or closes it:
// SQLite does not wait for the lock that a change to WAL mode needs.
func openCacheFile(ctx context.Context, p, file string) (*writerCache, error) {
	for end := time.Now().Add(writeBusyTimeout); ; {
		c, err := tryCacheFile(ctx, p, file)
		var coded sqliteCoder
		if err == nil || !errors.As(err, &coded) || coded.Code()&0xff != sqliteBusy || time.Now().After(end) {
			return c, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func tryCacheFile(ctx context.Context, p, file string) (*writerCache, error) {
	// NORMAL: a power cut may lose the last rows but never damages the file.
	dsn, err := fileURI(file, fmt.Sprintf("_busy_timeout=%d&_journal_mode=WAL&_pragma=journal_size_limit(%d)&_synchronous=NORMAL&_txlock=immediate&_pragma=page_size(%d)", writeBusyTimeout.Milliseconds(), writeJournalSizeLimit, cachePageSize))
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	fail := func(err error) (*writerCache, error) {
		db.Close()
		return nil, err
	}
	var mode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		return fail(err)
	}
	// Two processes may meet here with no file yet. The transaction takes the
	// write lock first (_txlock), so only one finds the file empty.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()
	var format, tables int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&format); err != nil {
		return fail(err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&tables); err != nil {
		return fail(err)
	}
	switch {
	case tables == 0:
		for _, q := range []string{sqlstore.CacheSchema, fmt.Sprintf("PRAGMA user_version=%d", cacheFormat)} {
			if _, err := tx.ExecContext(ctx, q); err != nil {
				return fail(err)
			}
		}
	case format != cacheFormat:
		tx.Rollback()
		return fail(fmt.Errorf("%w (%d, this version writes %d)", errCacheFormat, format, cacheFormat))
	}
	if err := tx.Commit(); err != nil {
		return fail(err)
	}
	return &writerCache{index: p, file: file, db: db, wal: mode == "wal"}, nil
}

// Use implements sqlstore.Cache. A damaged file is removed when that is
// possible, and the
// caller gets store.ErrCacheDamaged.
func (c *writerCache) Use(ctx context.Context, fn func(*sql.DB) error) error {
	if c.lost {
		return store.ErrCacheDamaged
	}
	err := fn(c.db)
	if !damaged(err) {
		return err
	}
	c.lost = true
	c.db.Close()
	if rerr := RemoveCache(c.index); rerr != nil {
		// The next open goes on without it.
		setDamaged(c.file, true)
	}
	return fmt.Errorf("%w (%w)", store.ErrCacheDamaged, err)
}

func (c *writerCache) Close() error {
	if c.lost {
		return nil
	}
	if c.spare {
		defer removeSpare(c.file)
		return c.db.Close()
	}
	if c.wal && c.db.Stats().InUse == 0 {
		checkpoint(context.Background(), c.db, c.file)
	}
	return c.db.Close()
}

// readerCache is the cache of a read store. It is opened for each use and
// closed again, so a server never keeps the file from being deleted or
// replaced; a cache that can't be read counts as none.
type readerCache struct {
	index string
	once  sync.Once
}

// Use implements sqlstore.Cache.
func (c *readerCache) Use(ctx context.Context, fn func(*sql.DB) error) error {
	p := CachePath(c.index)
	if !fileExists(p) {
		return nil
	}
	err := func() error {
		dsn, err := readDSN(p, readBusyTimeout)
		if err != nil {
			return err
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return err
		}
		defer db.Close()
		var format int
		if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&format); err != nil || format != cacheFormat {
			return err
		}
		return fn(db)
	}()
	if err != nil && ctx.Err() == nil {
		c.once.Do(func() { slog.Debug("the parse cache can't be read", "path", p, "error", err) })
		return nil
	}
	return err
}

func (c *readerCache) Close() error { return nil }

// removeOldCache removes the parse cache that versions up to v0.4.4 kept in
// the index itself, and gives its space back. Its rows are of another extractor
// version, so no run could use them. One row stays until the file is compacted:
// it tells the next run that a killed or failed one left that undone.
func removeOldCache(ctx context.Context, db *sql.DB, path string) error {
	var rows int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM (SELECT 1 FROM fact_cache LIMIT 1)").Scan(&rows); err != nil || rows == 0 {
		return err
	}
	store.BeginUpkeep(ctx)
	if _, err := db.ExecContext(ctx, "DELETE FROM fact_cache WHERE rowid<>(SELECT min(rowid) FROM fact_cache)"); err != nil {
		return err
	}
	var free, size int64
	if err := db.QueryRowContext(ctx, "PRAGMA freelist_count").Scan(&free); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&size); err != nil {
		return err
	}
	if free*size >= compactFrom {
		if _, err := compact(ctx, db); err != nil {
			return fmt.Errorf("compacting %s: %w", path, err)
		}
	}
	_, err := db.ExecContext(ctx, "DELETE FROM fact_cache")
	return err
}
