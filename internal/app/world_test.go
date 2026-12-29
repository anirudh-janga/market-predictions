package app_test

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

var thisMonth = domain.MonthOf(2026, time.June)

// openWithResearch opens a store that holds thirty years of random research data. The file is made once and copied for each test.
func openWithResearch(t *testing.T) *store.Store {
	t.Helper()
	file, err := researchFile()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "research.db")
	if err := os.WriteFile(path, file, 0o600); err != nil {
		t.Fatal(err)
	}
	return openAt(t, path)
}

var researchFile = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "research")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "research.db")
	db, err := store.Open(context.Background(), path)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(fillWithResearch(db), db.Close()); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

func fillWithResearch(db *store.Store) error {
	rng := rand.New(rand.NewPCG(9, 9))
	noise := func(mean, sd float64) func() float64 { return func() float64 { return mean + sd*rng.NormFloat64() } }
	constant := func(x float64) func() float64 { return func() float64 { return x } }
	all := map[timeline.Name]func() float64{
		series.Bills:        constant(0.003),
		series.MarketExcess: noise(0.005, 0.04),
	}
	for _, name := range slices.Sorted(maps.Keys(all)) { // in a fixed order, so that every run draws the same numbers
		obs, err := months(thisMonth.Add(-360), thisMonth, 1, 0, all[name])
		if err != nil {
			return err
		}
		if _, err := db.SaveObservations(context.Background(), name, obs, thisMonth.End()); err != nil {
			return err
		}
	}
	return nil
}
