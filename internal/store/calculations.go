package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveCalculation keeps a result and makes it the current one of its kind and subject. A
// result with the same key stands.
func (s *Store) SaveCalculation(ctx context.Context, c domain.Calculation) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO calculation (key, kind, subject, made, result, used)
		 VALUES (?, ?, ?, ?, ?, (SELECT coalesce(max(used), 0) + 1 FROM calculation))
		 ON CONFLICT (key) DO UPDATE SET used = excluded.used`,
		c.Key(), c.Kind(), c.Subject(), c.Made().String(), string(c.Result()))
	if err != nil {
		return fmt.Errorf("save the calculation %s for %s: %w", c.Kind(), c.Subject(), err)
	}
	return nil
}

// Calculation returns the result with a key, or ErrNotFound.
func (s *Store) Calculation(ctx context.Context, key string) (domain.Calculation, error) {
	c, err := scanCalculation(s.db.QueryRowContext(ctx,
		"SELECT kind, subject, key, made, result FROM calculation WHERE key = ?", key))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Calculation{}, fmt.Errorf("calculation: %w", ErrNotFound)
	}
	return c, err
}

// Calculations returns the current result of each kind about a subject, by kind.
func (s *Store) Calculations(ctx context.Context, subject string) ([]domain.Calculation, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT kind, subject, key, made, result FROM calculation
		 WHERE used IN (SELECT max(used) FROM calculation WHERE subject = ? GROUP BY kind) ORDER BY kind`, subject)
	if err != nil {
		return nil, fmt.Errorf("load calculations for %s: %w", subject, err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Calculation
	for rows.Next() {
		c, err := scanCalculation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func scanCalculation(row interface{ Scan(...any) error }) (domain.Calculation, error) {
	var kind, subject, key, made, result string
	if err := row.Scan(&kind, &subject, &key, &made, &result); err != nil {
		return domain.Calculation{}, fmt.Errorf("load a calculation: %w", err)
	}
	day, err := domain.ParseDate(made)
	if err != nil {
		return domain.Calculation{}, fmt.Errorf("load a calculation: %w", err)
	}
	return domain.NewCalculation(kind, subject, key, day, []byte(result))
}
