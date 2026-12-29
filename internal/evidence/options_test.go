package evidence_test

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/series"
)

// addOptions gives the world implied volatilities that sit a tenth, in logs, above a mix of
// what follows and noise.
func addOptions(t *testing.T, f fake, noise float64) {
	t.Helper()
	first, last := domain.MonthOf(1990, time.January), domain.MonthOf(2026, time.March)
	like, month := f[series.DailyVariance("hardw")].AsOf(last.Add(3).End()), domain.MonthOf(2005, time.January)
	f.add(t, series.DailyVariance(series.Apple), month, last.Add(3), func() float64 {
		variance, _ := like.At(month)
		month = month.Add(1)
		return variance
	})
	for asset, first := range map[string]domain.Month{series.DailyMarket: first, series.Apple: domain.MonthOf(2010, time.July)} {
		reader, m := f[series.DailyVariance(asset)].AsOf(last.Add(3).End()), first
		rng := rand.New(rand.NewPCG(3, 3)) // for each, as the order of a map varies
		f.add(t, series.ImpliedVolatility(asset), first, last, func() float64 {
			later, _ := reader.Window(m.Add(3), 3)
			m = m.Add(1)
			return math.Sqrt(252*(later[0]+later[1]+later[2])/3) * math.Exp(0.1+noise*rng.NormFloat64())
		})
	}
}

func TestOptionsCountOnlyIfTheyKnowSomething(t *testing.T) {
	if testing.Short() {
		t.Skip("fits hundreds of regressions")
	}
	informed := world(t, 0)
	addOptions(t, informed, 0.05) // far better than the past can tell
	got, err := evidence.Options(context.Background(), informed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Learned < 0.8 || math.Abs(got.StartingWeight()-got.Learned/2) > 0.026 || math.Abs(got.Gap-0.1) > 0.02 {
		t.Errorf("learned %v, starting with %v, gap %v", got.Learned, got.StartingWeight(), got.Gap)
	}
	if len(got.Later) != 2 || got.Later[0].From != "2007-01" || got.Later[0].Uncorrected >= got.Later[0].Alone {
		t.Errorf("later tests: %+v", got.Later)
	}

	noisy := world(t, 0)
	addOptions(t, noisy, 3)
	if got, err = evidence.Options(context.Background(), noisy); err != nil {
		t.Fatal(err)
	}
	if got.StartingWeight() != 0 || got.Later != nil {
		t.Errorf("noise got the weight %v, and the holdout was used: %+v", got.StartingWeight(), got.Later)
	}
}

func TestStartingWeight(t *testing.T) {
	passed, failed := evidence.OptionsTest{RSquared: 0.1, PValue: 0.01}, evidence.OptionsTest{RSquared: -0.1, PValue: 0.9}
	for name, c := range map[string]struct {
		report evidence.OptionsReport
		want   float64
	}{
		"all pass":           {evidence.OptionsReport{Learned: 0.7, Development: passed, Later: []evidence.OptionsTest{passed, passed}}, 0.35},
		"the company fails":  {evidence.OptionsReport{Learned: 0.8, Development: passed, Later: []evidence.OptionsTest{passed, failed}}, 0.2},
		"the market fails":   {evidence.OptionsReport{Learned: 0.8, Development: passed, Later: []evidence.OptionsTest{failed, passed}}, 0},
		"development failed": {evidence.OptionsReport{Learned: 0.8, Development: failed}, 0},
	} {
		if got := c.report.StartingWeight(); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
