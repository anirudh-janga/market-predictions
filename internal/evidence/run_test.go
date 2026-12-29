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
	"github.com/anirudh-janga/market-predictions/internal/premium"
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

// world is a century in which nothing can be forecast, except that the top value decile
// beats the bottom one by twice valuePremium a month, and that wild months come together.
func world(t *testing.T, valuePremium float64) fake {
	t.Helper()
	first, abroad, last := domain.MonthOf(1926, time.July), domain.MonthOf(1990, time.July), domain.MonthOf(2026, time.June)
	rng := rand.New(rand.NewPCG(7, 7))
	noise := func(mean, sd float64) func() float64 {
		return func() float64 { return mean + sd*rng.NormFloat64() }
	}
	f := fake{}
	price := 100.0
	f.add(t, series.StockPrice, first, last, func() float64 {
		price *= math.Exp(0.005 + 0.04*rng.NormFloat64())
		return price
	})
	f.add(t, series.CPI, first, last, func() float64 { return 10 })
	f.add(t, series.Dividend, first, last, func() float64 { return 1 })
	f.add(t, series.Earnings, first, last, func() float64 { return 5 })
	f.add(t, series.Bills, first, last, func() float64 { return 0.002 })
	f.add(t, series.MarketExcess, first, last, noise(0.006, 0.045))
	for _, factor := range []string{"hml", "rmw", "cma", "wml"} {
		mean := 0.0
		if factor == "hml" {
			mean = valuePremium
		}
		f.add(t, series.Factor("us", factor), first, last, noise(mean, 0.03))
		for _, region := range series.Regions() {
			f.add(t, series.Factor(region, factor), abroad, last, noise(mean, 0.03))
		}
	}
	for _, asset := range series.DailyAssets() {
		level, variances := 0.0, []float64{}
		f.add(t, series.DailyVariance(asset), first, last, func() float64 {
			level = 0.9*level + 0.3*rng.NormFloat64()
			variances = append(variances, 1e-4*math.Exp(level+0.3*rng.NormFloat64()))
			return variances[len(variances)-1]
		})
		f.add(t, series.DailyGrowth(asset), first, last, func() float64 {
			variance := variances[0]
			variances = variances[1:]
			return math.Sqrt(21*variance) * rng.NormFloat64()
		})
	}
	for _, p := range premium.All() {
		for d := 1; d <= 10; d++ {
			mean := 0.008
			if p == premium.Value {
				mean += valuePremium * (2*float64(d-1)/9 - 1)
			}
			f.add(t, series.Decile(p, d), first, last, noise(mean, 0.02))
		}
	}
	return f
}

// planted reports whether there is something for the model to find.
func planted(f evidence.Finding) bool {
	return f.Model == "value" || f.Study == evidence.StudyVolatility
}

// The whole procedure, from raw series to grades, must find what is there and claim
// nothing that is not.
func TestStudiesFindOnlyThePlantedEffect(t *testing.T) {
	if testing.Short() {
		t.Skip("takes over a minute; CI runs it in a job of its own")
	}
	ctx, data := context.Background(), world(t, 0.004)
	r, err := evidence.Develop(ctx, data)
	if err != nil {
		t.Fatal(err)
	}
	if want := 2 * (6 + 6 + 1 + 2); len(r.Findings) != want {
		t.Errorf("%d findings, want %d: 15 models at 2 horizons", len(r.Findings), want)
	}
	for _, f := range r.Findings {
		if f.Holdout != nil || f.Grade() > evidence.NotSupported {
			t.Errorf("%s has a holdout or a good grade after development alone", f.Model)
		}
		if found := f.Development.HolmPValue < 0.05; found != planted(f) {
			t.Errorf("%s at %d months: effect found is %t, with p = %v", f.Model, f.Months, found, f.Development.HolmPValue)
		}
	}
	if r.Nonlinear.Detected() {
		t.Errorf("nonlinear structure was found in noise: %+v", *r.Nonlinear)
	}

	confirmed, err := evidence.Confirm(ctx, data, r)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range confirmed.Findings {
		if ran := f.Holdout != nil; ran != planted(f) {
			t.Errorf("%s at %d months: holdout run is %t", f.Model, f.Months, ran)
		}
		if !planted(f) && f.Grade() != evidence.NotSupported {
			t.Errorf("%s at %d months was graded %s; there is nothing to find", f.Model, f.Months, f.Grade())
		}
	}
	for _, model := range []string{"value", "ewma", "three-windows"} {
		if f, _ := confirmed.Find(model, domain.OneMonth); f.Grade() != evidence.Weak {
			t.Errorf("%s was planted, and graded %s", model, f.Grade())
		}
	}
	if len(confirmed.Ranges) != 6 || len(confirmed.Fits) != 6 { // two models and the baseline at two horizons
		t.Errorf("%d ranges and %d fits, want 6 of each", len(confirmed.Ranges), len(confirmed.Fits))
	}
	average, best := confirmed.Ranges[0], confirmed.Ranges[1]
	if best.Score >= average.Score || math.Abs(best.Coverage-0.8) > 0.05 {
		t.Errorf("ranges %+v are no better than %+v", best, average)
	}
	if f, _ := r.Find("value", domain.OneMonth); f.Holdout != nil {
		t.Error("confirming changed the development report")
	}
	if _, err := evidence.Confirm(ctx, data, confirmed); err == nil {
		t.Error("the holdout could be run twice")
	}
}
