package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

var january = domain.MonthOf(2024, time.January)

func open(t *testing.T, path string) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func observations(t *testing.T, values ...float64) []timeline.Observation {
	t.Helper()
	var out []timeline.Observation
	for i, v := range values {
		m := january.Add(i)
		o, err := timeline.Observe(m, v, m.End())
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, o)
	}
	return out
}

func save(t *testing.T, s *store.Store, obs []timeline.Observation, retrieved domain.Date, want int) {
	t.Helper()
	n, err := s.SaveObservations(context.Background(), "x", obs, retrieved)
	if err != nil {
		t.Fatal(err)
	}
	if n != want {
		t.Errorf("added %d figures, want %d", n, want)
	}
}

func TestSavingTwiceChangesNothing(t *testing.T) {
	// The name checks that the path is not misread as a connection option.
	path := filepath.Join(t.TempDir(), "my data?mode=ro#1.db")
	day := january.Add(6).End()
	s := open(t, path)
	save(t, s, observations(t, 1, 2), day, 2)
	save(t, s, observations(t, 1, 2), day, 0)
	save(t, open(t, path), observations(t, 1, 2, 3), day, 1)
}

func TestRevisionKeepsWhatWasKnownBefore(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "a.db"))
	revised := january.Add(6).End()
	save(t, s, observations(t, 1, 2), january.Add(2).End(), 2)
	save(t, s, observations(t, 1, 5), revised, 1)
	save(t, s, observations(t, 1, 5), revised.AddDays(1), 0)

	got, err := s.Series(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	february := january.Add(1)
	if v, _ := got.AsOf(revised.AddDays(-1)).At(february); v != 2 {
		t.Errorf("before the revision the value was %v, want 2", v)
	}
	if v, _ := got.AsOf(revised).At(february); v != 5 {
		t.Errorf("after the revision the value was %v, want 5", v)
	}
}

func TestMissingSeries(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "a.db"))
	if _, err := s.Series(context.Background(), "nothing"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestRepeatedMonthIsRejected(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "a.db"))
	twice := append(observations(t, 1), observations(t, 2)...)
	if _, err := s.SaveObservations(context.Background(), "x", twice, january.End()); err == nil {
		t.Error("two values for one month were accepted")
	}
}

// Each round has several openers create the same new file and write to it at once.
func TestSeveralProcessesCanOpenAndWrite(t *testing.T) {
	for range 10 {
		path := filepath.Join(t.TempDir(), "a.db")
		var wg sync.WaitGroup
		for i := range 8 {
			wg.Go(func() {
				s, err := store.Open(context.Background(), path)
				if err != nil {
					t.Error(err)
					return
				}
				defer func() { _ = s.Close() }()
				if _, err := s.SaveObservations(context.Background(), timeline.Name(rune('a'+i)), observations(t, 1, 2, 3), january.End()); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	}
}

func TestChangesByAnotherProgramAreNoticed(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "shared.db")
	here, there := open(t, path), open(t, path)
	mark := func() domain.Changes {
		t.Helper()
		c, err := here.Changes(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := mark()
	if again := mark(); again != first {
		t.Errorf("the mark went from %v to %v without a change", first, again)
	}
	note, err := domain.NewNote("EXM", "x", "https://example.com", domain.MonthOf(2026, time.June).End())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := there.SaveNote(ctx, note); err != nil {
		t.Fatal(err)
	}
	noted := mark()
	if noted.Any == first.Any || noted.Inputs != first.Inputs {
		t.Errorf("after a note: %v, was %v; want a change, but none to what forecasts use", noted, first)
	}
	save(t, there, observations(t, 1, 2), domain.MonthOf(2026, time.June).End(), 2)
	if got := mark(); got.Any == noted.Any || got.Inputs == noted.Inputs {
		t.Errorf("after new figures: %v, was %v", got, noted)
	}
	figures := mark()
	save(t, there, observations(t, 1, 3), domain.MonthOf(2026, time.June).End(), 1)
	if got := mark(); got.Inputs == figures.Inputs {
		t.Error("a figure revised twice in a day was not noticed")
	}
	before, cancelled := mark(), cancelled()
	if _, err := here.Changes(cancelled); err == nil {
		t.Fatal("a cancelled look succeeded")
	}
	if got := mark(); got.Any <= before.Any {
		t.Errorf("the mark went from %v to %v; a change during the failure would be missed", before, got)
	}
}

func cancelled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}
