package store

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveOpinion keeps an opinion and reports whether it is new.
func (s *Store) SaveOpinion(ctx context.Context, o domain.Opinion) (bool, error) {
	result, err := s.db.ExecContext(ctx,
		"INSERT INTO opinion (ticker, made, author, lean, text) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
		o.Ticker().String(), o.Made().String(), o.Author(), o.Lean(), o.Text())
	if err != nil {
		return false, fmt.Errorf("save an opinion on %s: %w", o.Ticker(), err)
	}
	added, err := result.RowsAffected()
	return added > 0, err
}

// Opinions returns the opinions on a company, newest first.
func (s *Store) Opinions(ctx context.Context, t domain.Ticker) ([]domain.Opinion, error) {
	out, err := s.opinions(ctx, "SELECT ticker, made, author, lean, text FROM opinion WHERE ticker = ? ORDER BY made DESC, id DESC", t.String())
	if err != nil {
		return nil, fmt.Errorf("load opinions on %s: %w", t, err)
	}
	return out, nil
}

// AllOpinions returns every opinion kept, oldest first.
func (s *Store) AllOpinions(ctx context.Context) ([]domain.Opinion, error) {
	out, err := s.opinions(ctx, "SELECT ticker, made, author, lean, text FROM opinion ORDER BY made, id")
	if err != nil {
		return nil, fmt.Errorf("load opinions: %w", err)
	}
	return out, nil
}

func (s *Store) opinions(ctx context.Context, query string, args ...any) ([]domain.Opinion, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Opinion
	for rows.Next() {
		var ticker, made, author, lean, text string
		if err := rows.Scan(&ticker, &made, &author, &lean, &text); err != nil {
			return nil, err
		}
		day, err := domain.ParseDate(made)
		if err != nil {
			return nil, err
		}
		t, err := domain.NewTicker(ticker)
		if err != nil {
			return nil, err
		}
		o, err := domain.NewOpinion(t, lean, text, author, day)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
