package evidence_test

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// A forecaster that knows the future must be found to help, and one that guesses must not.
func TestVolatilityStudy(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	var returns []float64
	level := 0.0
	market := func() float64 {
		level = 0.97*level + 0.12*rng.NormFloat64()
		returns = append(returns, 0.04*math.Exp(level)*rng.NormFloat64())
		return returns[len(returns)-1]
	}
	data := fake{}
	first, last := domain.MonthOf(1926, time.July), domain.MonthOf(2026, time.June)
	data.add(t, french.FactorSeries("us", "mkt-rf"), first, last, market)
	data.add(t, french.FactorSeries("us", "rf"), first, last, func() float64 { return 0 })
	published, err := evidence.First()
	if err != nil {
		t.Fatal(err)
	}
	ahead := func(_ context.Context, known []float64, months []int) ([]float64, bool, error) {
		out := make([]float64, len(months))
		for i, m := range months {
			out[i] = stats.StdDev(returns[len(known) : len(known)+m])
		}
		return out, true, nil
	}
	guess := func(_ context.Context, _ []float64, months []int) ([]float64, bool, error) {
		out := make([]float64, len(months))
		for i := range out {
			out[i] = math.Exp(rng.NormFloat64())
		}
		return out, false, nil
	}
	for _, test := range []struct {
		name     string
		forecast func(context.Context, []float64, []int) ([]float64, bool, error)
		want     evidence.Grade
		failed   bool
	}{
		{"knows the future", ahead, evidence.Untested, false}, // promising, but the holdout has not been run
		{"guesses", guess, evidence.NotSupported, true},
	} {
		r, err := evidence.DevelopVolatility(context.Background(), data, test.forecast, published)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Findings) != 3 || (r.FailedFits > 0) != test.failed {
			t.Errorf("%s: %d findings, %d failed fits", test.name, len(r.Findings), r.FailedFits)
		}
		for _, f := range r.Findings {
			if f.Years > 1 && test.want == evidence.Untested {
				continue // too few separate outcomes to be sure of finding even this
			}
			if f.Grade() != test.want {
				t.Errorf("%s at %d years: %s, want %s; p = %v", test.name, f.Years, f.Grade(), test.want, f.Development.HolmPValue)
			}
		}
	}
}
