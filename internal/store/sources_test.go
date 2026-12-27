package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

func TestAFailedAttemptKeepsTheDayOfTheLastUpdate(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "a.db")
	s, day := open(t, path), january.End()
	for _, a := range []struct {
		source, problem string
		day             domain.Date
		added           int
	}{{"x", "down", day, 0}, {"y", "", day, 7}, {"y", "down", day.AddDays(3), 2}, {"z", "down", day, 0}, {"z", "", day.AddDays(1), 1}} {
		attempt, err := domain.NewAttempt(a.source, a.day, a.added, a.problem)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveAttempts(ctx, []domain.Attempt{attempt}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := open(t, path).Histories(ctx)
	if err != nil || len(got) != 3 {
		t.Fatalf("got %v, %v; want three sources", got, err)
	}
	if _, ever := got[0].Updated(); ever || got[0].Problem() != "down" {
		t.Errorf("a source that never worked: %+v", got[0])
	}
	if updated, _ := got[1].Updated(); updated != day || got[1].Day() != day.AddDays(3) || got[1].Added() != 2 || got[1].Problem() != "down" {
		t.Errorf("a source that failed after an update: %+v", got[1])
	}
	if updated, _ := got[2].Updated(); updated != day.AddDays(1) || got[2].Problem() != "" {
		t.Errorf("a source that works again: %+v", got[2])
	}
}
