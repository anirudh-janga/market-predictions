package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveQuotes stores closing prices and returns how many were new or changed.
func (s *Store) SaveQuotes(ctx context.Context, t domain.Ticker, quotes []domain.Quote) (int, error) {
	changed := 0
	err := s.write(ctx, func(tx *sql.Tx) error {
		upsert, err := tx.PrepareContext(ctx,
			`INSERT INTO quote (ticker, day, usd) VALUES (?, ?, ?)
			 ON CONFLICT DO UPDATE SET usd = excluded.usd WHERE usd <> excluded.usd`)
		if err != nil {
			return err
		}
		defer func() { _ = upsert.Close() }()
		for _, q := range quotes {
			result, err := upsert.ExecContext(ctx, t.String(), q.Day().String(), q.Price().USD())
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			changed += int(n)
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("save prices of %s: %w", t, err)
	}
	return changed, nil
}

// Quotes returns the stored prices of a ticker up to and including a day, oldest first.
// The error is ErrNotFound if there are none.
func (s *Store) Quotes(ctx context.Context, t domain.Ticker, until domain.Date) ([]domain.Quote, error) {
	out, err := s.quotes(ctx, t, until)
	if err != nil {
		return nil, fmt.Errorf("load prices of %s: %w", t, err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("prices of %s: %w", t, ErrNotFound)
	}
	return out, nil
}

func (s *Store) quotes(ctx context.Context, t domain.Ticker, until domain.Date) ([]domain.Quote, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT day, usd FROM quote WHERE ticker = ? AND day <= ? ORDER BY day", t.String(), until.String())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Quote
	for rows.Next() {
		var day string
		var usd float64
		if err := rows.Scan(&day, &usd); err != nil {
			return nil, err
		}
		d, err := domain.ParseDate(day)
		if err != nil {
			return nil, err
		}
		p, err := domain.NewPrice(usd)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.NewQuote(d, p))
	}
	return out, rows.Err()
}
