package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/store"
)

func quote(t *testing.T, day string, usd float64) domain.Quote {
	t.Helper()
	d, err := domain.ParseDate(day)
	if err != nil {
		t.Fatal(err)
	}
	p, err := domain.NewPrice(usd)
	if err != nil {
		t.Fatal(err)
	}
	return domain.NewQuote(d, p)
}

func TestQuotes(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "q.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	ticker, err := domain.NewTicker("EXM")
	if err != nil {
		t.Fatal(err)
	}
	a, b := quote(t, "2026-01-02", 100), quote(t, "2026-01-05", 102)
	halved, restated := quote(t, "2026-01-05", 51), quote(t, "2026-01-02", 50)
	for _, step := range []struct {
		quotes []domain.Quote
		want   int
	}{
		{[]domain.Quote{b, a}, 2},
		{[]domain.Quote{a, b}, 0},   // the same download again
		{[]domain.Quote{halved}, 1}, // a short download after a split of two for one
	} {
		if n, err := s.SaveQuotes(ctx, ticker, step.quotes); err != nil || n != step.want {
			t.Errorf("saved %d, %v; want %d", n, err, step.want)
		}
	}
	got, err := s.Quotes(ctx, ticker, a.Day())
	if err != nil || len(got) != 1 || got[0] != restated {
		t.Errorf("prices up to %s: %v, %v", a.Day(), got, err)
	}
	if _, err := s.Quotes(ctx, ticker, a.Day().AddDays(-1)); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("before the first price: %v", err)
	}
}
