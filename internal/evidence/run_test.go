package evidence_test

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

type fake map[timeline.Name]timeline.Series

func (f fake) Series(_ context.Context, name timeline.Name) (timeline.Series, error) {
	s, ok := f[name]
	if !ok {
		return timeline.Series{}, fmt.Errorf("no series %s", name)
	}
	return s, nil
}

func (f fake) add(t *testing.T, name timeline.Name, first, last domain.Month, value func() float64) {
	t.Helper()
	var obs []timeline.Observation
	for m := first; m.Sub(last) <= 0; m = m.Add(1) {
		o, err := timeline.Observe(m, value(), m.End())
		if err != nil {
			t.Fatal(err)
		}
		obs = append(obs, o)
	}
	s, err := timeline.NewSeries(name, obs)
	if err != nil {
		t.Fatal(err)
	}
	f[name] = s
}

// world is a century in which prices move at random. If wild months come together, which they
// do by as much as persistence, from 0 to 1, the size of the movements can be forecast.
func world(t *testing.T, persistence float64) fake {
	t.Helper()
	first, last := domain.MonthOf(1926, time.July), domain.MonthOf(2026, time.June)
	rng := rand.New(rand.NewPCG(7, 7))
	f := fake{}
	f.add(t, series.MarketExcess, first, last, func() float64 { return 0.006 + 0.045*rng.NormFloat64() })
	for _, asset := range series.DailyAssets() {
		level, variances := 0.0, []float64{}
		f.add(t, series.DailyVariance(asset), first, last, func() float64 {
			level = persistence*level + 0.3*rng.NormFloat64()
			variances = append(variances, 1e-4*math.Exp(level+0.3*rng.NormFloat64()))
			return variances[len(variances)-1]
		})
		f.add(t, series.DailyGrowth(asset), first, last, func() float64 {
			variance := variances[0]
			variances = variances[1:]
			return math.Sqrt(21*variance) * rng.NormFloat64()
		})
	}
	return f
}

// The whole procedure, from raw series to grades, must find what is there.
func TestStudyFindsThePlantedEffect(t *testing.T) {
	if testing.Short() {
		t.Skip("takes long; CI runs it in a job of its own")
	}
	ctx, data := context.Background(), world(t, 0.9)
	r, err := evidence.Develop(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 4 {
		t.Errorf("%d findings, want 4: 2 models at 2 horizons", len(r.Findings))
	}
	for _, f := range r.Findings {
		if f.Holdout != nil || f.Grade() > evidence.NotSupported {
			t.Errorf("%s has a holdout or a good grade after development alone", f.Model)
		}
	}
	confirmed, err := evidence.Confirm(ctx, data, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range confirmed.Findings {
		if f.Grade() != evidence.Weak {
			t.Errorf("%s at %d months was planted, and graded %s", f.Model, f.Months, f.Grade())
		}
	}
	if len(confirmed.Ranges) != 6 || len(confirmed.Fits) != 6 { // two models and the baseline at two horizons
		t.Errorf("%d ranges and %d fits, want 6 of each", len(confirmed.Ranges), len(confirmed.Fits))
	}
	average, best := confirmed.Ranges[0], confirmed.Ranges[1]
	if best.Score >= average.Score || math.Abs(best.Coverage-0.8) > 0.05 {
		t.Errorf("ranges %+v are no better than %+v", best, average)
	}
	if r.HoldoutRun() {
		t.Error("confirming changed the development report")
	}
	if _, err := evidence.Confirm(ctx, data, confirmed); err == nil {
		t.Error("the holdout could be run twice")
	}
}

// It must claim nothing where there is nothing to find, and leave the holdout alone.
func TestStudyClaimsNothingOnNoise(t *testing.T) {
	if testing.Short() {
		t.Skip("takes long; CI runs it in a job of its own")
	}
	ctx, data := context.Background(), world(t, 0)
	r, err := evidence.Develop(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := evidence.Confirm(ctx, data, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range confirmed.Findings {
		if f.Holdout != nil || f.Grade() != evidence.NotSupported {
			t.Errorf("%s at %d months: grade %s, p = %v, on noise", f.Model, f.Months, f.Grade(), f.Development.HolmPValue)
		}
	}
}
