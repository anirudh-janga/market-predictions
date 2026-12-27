package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveAttempts keeps the attempts as the last ones at their sources. A failed one leaves
// the day of the last update as it was.
func (s *Store) SaveAttempts(ctx context.Context, attempts []domain.Attempt) error {
	err := s.write(ctx, func(tx *sql.Tx) error {
		for _, a := range attempts {
			_, err := tx.ExecContext(ctx,
				`INSERT INTO source (name, tried, added, problem, updated) VALUES (?1, ?2, ?3, ?4, iif(?4 = '', ?2, NULL))
				 ON CONFLICT DO UPDATE SET tried = excluded.tried, added = excluded.added, problem = excluded.problem,
				 updated = coalesce(excluded.updated, updated)`,
				a.Source(), a.Day().String(), a.Added(), a.Problem())
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save what the update did: %w", err)
	}
	return nil
}

// Histories returns what is known of every source that was ever tried, by name.
func (s *Store) Histories(ctx context.Context) ([]domain.History, error) {
	out, err := s.histories(ctx)
	if err != nil {
		return nil, fmt.Errorf("load what the last update did: %w", err)
	}
	return out, nil
}

func (s *Store) histories(ctx context.Context) ([]domain.History, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT name, tried, added, problem, updated FROM source ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.History
	for rows.Next() {
		var name, tried, problem string
		var added int
		var updated sql.NullString
		if err := rows.Scan(&name, &tried, &added, &problem, &updated); err != nil {
			return nil, err
		}
		h, err := decodeHistory(name, tried, added, problem, updated)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func decodeHistory(name, tried string, added int, problem string, updated sql.NullString) (domain.History, error) {
	day, err := domain.ParseDate(tried)
	if err != nil {
		return domain.History{}, err
	}
	last, err := domain.NewAttempt(name, day, added, problem)
	if err != nil || !updated.Valid {
		return domain.NewHistory(last, nil), err
	}
	worked, err := domain.ParseDate(updated.String)
	return domain.NewHistory(last, &worked), err
}
