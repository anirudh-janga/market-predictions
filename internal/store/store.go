// Package store keeps the program's data in a SQLite file. No other package sees SQL.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"slices"
	"sync"
	"time"

	"modernc.org/sqlite" // the pure Go driver, registered as "sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

const openTimeout = 15 * time.Second

// ErrNotFound is returned when the requested data has not been stored.
var ErrNotFound = domain.ErrNotFound

//go:embed migrations/*.sql
var migrations embed.FS

// Store is an open database. It is safe for concurrent use, also by several processes.
type Store struct {
	db *sql.DB

	watching sync.Mutex
	watcher  *sql.Conn // opened when changes are first asked for
	seen     int64     // SQLite's mark, which can only be compared within a connection
	changed  int64     // how often the mark has differed
}

// Open opens the database file at path, creating it or bringing it up to date as needed.
func Open(ctx context.Context, path string) (*Store, error) {
	query := url.Values{
		"_pragma": {"journal_mode(WAL)", "busy_timeout(10000)", "foreign_keys(1)"},
		"_txlock": {"immediate"}, // take the write lock at the start, so that it can wait
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: url.PathEscape(path), RawQuery: query.Encode()}).String())
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	s := &Store{db: db}
	if err := s.migrateWhenFree(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("open database %s: %w", path, err), db.Close())
	}
	return s, nil
}

// Close releases the database.
func (s *Store) Close() error {
	s.watching.Lock()
	defer s.watching.Unlock()
	s.stopWatching()
	return s.db.Close()
}

// migrateWhenFree retries while another process is creating the same file. SQLite does not
// apply its busy timeout to the first switch of a file to write-ahead logging.
func (s *Store) migrateWhenFree(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	for {
		err := s.migrate(ctx)
		var failure *sqlite.Error
		if !errors.As(err, &failure) || failure.Code()&0xff != sqlite3.SQLITE_BUSY {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// migrate applies, in one transaction, every migration the file has not yet had. The
// file's user_version counts those applied.
func (s *Store) migrate(ctx context.Context) error {
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	slices.Sort(names)
	return s.write(ctx, func(tx *sql.Tx) error {
		var applied int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&applied); err != nil {
			return err
		}
		if applied > len(names) {
			return fmt.Errorf("the file was written by a newer version of this program")
		}
		for _, name := range names[applied:] {
			if err := applyMigration(ctx, tx, name); err != nil {
				return fmt.Errorf("apply %s: %w", name, err)
			}
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(names)))
		return err
	})
}

func applyMigration(ctx context.Context, tx *sql.Tx, name string) error {
	text, err := migrations.ReadFile(name)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, string(text))
	return err
}

// write runs f in a transaction, committing only if it succeeds.
func (s *Store) write(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}
