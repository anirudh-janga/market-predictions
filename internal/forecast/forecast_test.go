package forecast_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/forecast"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

var start = domain.MonthOf(1980, time.January)

type fake map[timeline.Name]timeline.Series

func (f fake) Series(_ context.Context, name timeline.Name) (timeline.Series, error) {
	s, ok := f[name]
	if !ok {
		return timeline.Series{}, fmt.Errorf("no series %s", name)
	}
	return s, nil
}

// world holds the given number of months of random data. A longer one begins the same.
func world(t *testing.T, months int) fake {
	t.Helper()
	f := fake{}
	names := []timeline.Name{series.StockPrice, series.Dividend, series.Earnings, series.CPI, series.MarketExcess, series.Bills}
	for _, p := range premium.ForCompanies() {
		for d := 1; d <= premium.Deciles; d++ {
			names = append(names, series.Decile(p, d))
		}
	}
	for i, name := range names {
		rng := rand.New(rand.NewPCG(1, uint64(i)))
		centre, spread := 0.005, 0.05
		if i < 4 { // levels, not returns
			centre, spread = 100, 20
		}
		obs := make([]timeline.Observation, months)
		for j := range obs {
			m := start.Add(j)
			var err error
			if obs[j], err = timeline.Observe(m, centre+spread*(rng.Float64()-0.5), m.End()); err != nil {
				t.Fatal(err)
			}
		}
		s, err := timeline.NewSeries(name, obs)
		if err != nil {
			t.Fatal(err)
		}
		f[name] = s
	}
	return f
}

func TestLearningIgnoresWhatWasNotYetPublic(t *testing.T) {
	learn := func(months int, day domain.Date) forecast.Forecaster {
		f, err := forecast.Learn(context.Background(), world(t, months), evidence.Report{}, day)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	day := start.Add(299).End()
	then, now := learn(300, day), learn(420, day)
	if !reflect.DeepEqual(then, now) {
		t.Error("data from after the day changed what was learnt")
	}
	if later := learn(420, start.Add(419).End()); reflect.DeepEqual(now, later) {
		t.Error("ten more years of data changed nothing")
	}
}

func TestLearningNeedsData(t *testing.T) {
	if _, err := forecast.Learn(context.Background(), fake{}, evidence.Report{}, start.End()); err == nil {
		t.Error("learnt from nothing")
	}
}

func TestWeakScoresHaveNoDirection(t *testing.T) {
	for x, want := range map[float64]forecast.Direction{
		1: forecast.Up, 0.21: forecast.Up, 0.2: forecast.Neither, 0: forecast.Neither, -0.2: forecast.Neither, -0.21: forecast.Down,
	} {
		if got := forecast.DirectionOf(x); got != want {
			t.Errorf("%v points %d, want %d", x, got, want)
		}
	}
}
