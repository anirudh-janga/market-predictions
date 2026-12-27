package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// SaveCompany adds a listing to those followed, or updates its name and number.
func (s *Store) SaveCompany(ctx context.Context, l domain.Listing) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO company (ticker, cik, name) VALUES (?, ?, ?)
		 ON CONFLICT DO UPDATE SET cik = excluded.cik, name = excluded.name`,
		l.Ticker().String(), l.CIK().String(), l.Name())
	if err != nil {
		return fmt.Errorf("save company %s: %w", l.Ticker(), err)
	}
	return nil
}

// RemoveCompany takes a listing off those followed, or returns ErrNotFound. Nothing else that
// is known about the company is removed.
func (s *Store) RemoveCompany(ctx context.Context, t domain.Ticker) error {
	result, err := s.db.ExecContext(ctx, "DELETE FROM company WHERE ticker = ?", t.String())
	if err != nil {
		return fmt.Errorf("remove company %s: %w", t, err)
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, fmt.Errorf("remove company %s: %w", t, ErrNotFound))
	}
	return nil
}

// Company returns a followed listing, or ErrNotFound.
func (s *Store) Company(ctx context.Context, t domain.Ticker) (domain.Listing, error) {
	var cik, name string
	err := s.db.QueryRowContext(ctx, "SELECT cik, name FROM company WHERE ticker = ?", t.String()).Scan(&cik, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Listing{}, fmt.Errorf("company %s: %w", t, ErrNotFound)
	}
	if err != nil {
		return domain.Listing{}, fmt.Errorf("load company %s: %w", t, err)
	}
	return decodeListing(t.String(), cik, name)
}

// Companies returns every followed listing, by ticker.
func (s *Store) Companies(ctx context.Context) ([]domain.Listing, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT ticker, cik, name FROM company ORDER BY ticker")
	if err != nil {
		return nil, fmt.Errorf("load companies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Listing
	for rows.Next() {
		var ticker, cik, name string
		if err := rows.Scan(&ticker, &cik, &name); err != nil {
			return nil, fmt.Errorf("load companies: %w", err)
		}
		l, err := decodeListing(ticker, cik, name)
		if err != nil {
			return nil, fmt.Errorf("load companies: %w", err)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func decodeListing(ticker, cik, name string) (domain.Listing, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return domain.Listing{}, err
	}
	c, err := domain.ParseCIK(cik)
	if err != nil {
		return domain.Listing{}, err
	}
	return domain.NewListing(t, c, name), nil
}
