package store

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Changes returns marks that differ once the data has changed, also by another process.
// It is cheap enough to ask every few seconds.
func (s *Store) Changes(ctx context.Context) (domain.Changes, error) {
	s.watching.Lock()
	defer s.watching.Unlock()
	out, err := s.changes(ctx)
	if err != nil {
		s.stopWatching() // a new connection may work, and its mark counts as a change
		return domain.Changes{}, fmt.Errorf("watch for changes: %w", err)
	}
	return out, nil
}

func (s *Store) stopWatching() {
	if s.watcher != nil {
		_ = s.watcher.Close() // hands it back to the pool
		s.watcher = nil
	}
}

func (s *Store) changes(ctx context.Context) (domain.Changes, error) {
	if s.watcher == nil {
		// SQLite's mark tells only of changes by other connections, so this one never writes.
		conn, err := s.db.Conn(ctx)
		if err != nil {
			return domain.Changes{}, err
		}
		s.watcher = conn
	}
	var out domain.Changes
	if err := s.watcher.QueryRowContext(ctx, "PRAGMA data_version").Scan(&out.Any); err != nil {
		return domain.Changes{}, err
	}
	err := s.watcher.QueryRowContext(ctx, `SELECT
		(SELECT count(*) || ' ' || coalesce(group_concat(ticker || cik), '') FROM company) || ' ' ||
		(SELECT count(*) || ' ' || total(usd) FROM quote) || ' ' ||
		(SELECT count(*) FROM observation)`).Scan(&out.Inputs)
	return out, err
}
