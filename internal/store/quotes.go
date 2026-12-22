package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// splitTolerance separates a split from corrections and rounding. The smallest usual
// split, five shares for four, moves prices by a fifth.
const splitTolerance = 0.05

// SaveQuotes stores closing prices and returns how many were new or changed. If the new
// prices show that shares were split since the last download, older stored prices are
// restated in the new shares, so that the history has no false jump.
func (s *Store) SaveQuotes(ctx context.Context, t domain.Ticker, quotes []domain.Quote) (int, error) {
	changed := 0
	err := s.write(ctx, func(tx *sql.Tx) error {
		if err := restateForSplit(ctx, tx, t, quotes); err != nil {
			return err
		}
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

func restateForSplit(ctx context.Context, tx *sql.Tx, t domain.Ticker, quotes []domain.Quote) error {
	if len(quotes) == 0 {
		return nil
	}
	first := quotes[0].Day()
	var ratios []float64
	for _, q := range quotes {
		if q.Day().Before(first) {
			first = q.Day()
		}
		var old float64
		err := tx.QueryRowContext(ctx, "SELECT usd FROM quote WHERE ticker = ? AND day = ?", t.String(), q.Day().String()).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		ratios = append(ratios, q.Price().USD()/old)
	}
	if len(ratios) == 0 {
		return nil
	}
	slices.Sort(ratios)
	ratio := ratios[len(ratios)/2] // the median, so that one corrected price is not taken for a split
	if math.Abs(ratio-1) < splitTolerance {
		return nil
	}
	_, err := tx.ExecContext(ctx, "UPDATE quote SET usd = usd * ? WHERE ticker = ? AND day < ?", ratio, t.String(), first.String())
	return err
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
