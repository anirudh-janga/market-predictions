package store

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveNote keeps a note and reports whether it is new.
func (s *Store) SaveNote(ctx context.Context, n domain.Note) (bool, error) {
	result, err := s.db.ExecContext(ctx,
		"INSERT INTO note (subject, made, source, text) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING",
		n.Subject(), n.Made().String(), n.Source(), n.Text())
	if err != nil {
		return false, fmt.Errorf("save a note on %s: %w", n.Subject(), err)
	}
	added, err := result.RowsAffected()
	return added > 0, err
}

// Notes returns the notes on a subject, newest first.
func (s *Store) Notes(ctx context.Context, subject string) ([]domain.Note, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT text, source, made FROM note WHERE subject = ? ORDER BY made DESC, id DESC", subject)
	if err != nil {
		return nil, fmt.Errorf("load notes on %s: %w", subject, err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Note
	for rows.Next() {
		var text, source, made string
		if err := rows.Scan(&text, &source, &made); err != nil {
			return nil, fmt.Errorf("load notes on %s: %w", subject, err)
		}
		day, err := domain.ParseDate(made)
		if err != nil {
			return nil, fmt.Errorf("load notes on %s: %w", subject, err)
		}
		n, err := domain.NewNote(subject, text, source, day)
		if err != nil {
			return nil, fmt.Errorf("load notes on %s: %w", subject, err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
