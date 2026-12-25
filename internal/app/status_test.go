package app_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

func TestStatusSurvivesARestart(t *testing.T) {
	t.Parallel()
	ctx, clock, path := context.Background(), newClock(), filepath.Join(t.TempDir(), "a.db")
	start := func(e exchange) *app.Service { return service(t, openAt(t, path), evidence.Report{}, e, clock) }
	check := func(s *app.Service, want app.Freshness) app.Status {
		t.Helper()
		got, err := s.Status(ctx)
		if err != nil || got.Data != want || got.Worker != compute.Ready {
			t.Errorf("got %+v, %v; want %+v", got, err, want)
		}
		return got
	}

	s := start(exchange{})
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	check(s, app.Freshness{Sources: 2, Untried: 2})
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	check(start(exchange{}), app.Freshness{Sources: 2, Known: true})

	clock.now = clock.now.Add(5 * 24 * time.Hour)
	s = start(exchange{down: true})
	check(s, app.Freshness{Sources: 2, Known: true, Days: 5})
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(24 * time.Hour)
	got := check(start(exchange{}), app.Freshness{Sources: 2, Failed: 1, Known: true, Days: 6}) // the prices are older than the accounts
	want := app.Source{Refreshed: app.Refreshed{Dataset: "EXM prices", Error: "no answer; a price file can be imported instead", Ticker: "EXM"}, Tried: "2026-07-05", Updated: "2026-06-30"}
	if len(got.Sources) != 2 || got.Sources[1] != want {
		t.Errorf("got %+v, want the last to be %+v", got.Sources, want)
	}
}

func TestAnInterruptedRefreshIsNotKept(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, open(t), evidence.Report{}, exchange{}, newClock())
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	if err := interrupted(s); err == nil {
		t.Error("an interrupted refresh succeeded")
	}
	if got, err := s.Status(ctx); err != nil || got.Data.Untried != 2 {
		t.Errorf("got %+v, %v; want nothing known", got, err)
	}
}

func interrupted(s *app.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.Refresh(ctx)
	return err
}
