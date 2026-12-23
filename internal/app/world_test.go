package app_test

import (
	"context"
	"errors"
	"maps"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/store"
)

var thisMonth = domain.MonthOf(2026, time.June)

// openWithResearch opens a store that holds thirty years of random research data, in which
// higher deciles do better. The file is made once and copied for each test.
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
	price := 100.0
	all := map[string]func() float64{
		shiller.Price:                       func() float64 { price *= math.Exp(0.005 + 0.04*rng.NormFloat64()); return price },
		shiller.CPI:                         constant(10),
		shiller.Dividend:                    constant(1),
		shiller.Earnings:                    constant(5),
		french.FactorSeries("us", "rf"):     constant(0.003),
		french.FactorSeries("us", "mkt-rf"): noise(0.005, 0.04),
	}
	for _, sort := range []string{"value", "profitability", "investment", "momentum"} {
		for d := 1; d <= 10; d++ {
			all[french.DecileSeries(sort, d)] = noise(0.008+0.001*float64(d), 0.02)
			if d < 10 {
				all[french.BreakpointSeries(sort, 10*d)] = constant(float64(d) * map[bool]float64{true: 0.1, false: 10}[sort == "value"])
			}
		}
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
