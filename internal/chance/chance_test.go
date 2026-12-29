package chance_test

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/chance"
	"github.com/anirudh-janga/market-predictions/internal/domain"
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// curve is a forecast whose yearly log return has the given middle and spread.
func curve(t *testing.T, h domain.Horizon, middle, spread float64) domain.Forecast {
	t.Helper()
	const z = 1.2815515655446004 // holds the central 80%
	level := must[domain.Probability](t)(domain.NewProbability(0.8))
	i := must[domain.Interval](t)(domain.NewInterval(math.Expm1(middle-z*spread), math.Expm1(middle+z*spread), level))
	day := domain.MonthOf(2026, time.June).End()
	q := domain.NewQuote(day, must[domain.Price](t)(domain.NewPrice(100)))
	return must[domain.Forecast](t)(domain.NewForecast(
		must[domain.Ticker](t)(domain.NewTicker("EXM")), day, q, h,
		must[domain.Basis](t)(domain.NewBasis("1", "test", i)), math.Expm1(middle), i, level, level))
}

// The events must happen as often as stated when prices follow the forecast.
func TestChancesMatchSimulation(t *testing.T) {
	const trials = 200_000
	for _, h := range domain.Horizons() {
		f := curve(t, h, 0.08, 0.5)
		came := map[chance.Event]float64{}
		rng := rand.New(rand.NewPCG(3, 3))
		for range trials {
			growth := math.Expm1((0.08 + 0.5*rng.NormFloat64()) * h.Years())
			for _, e := range chance.Events() {
				if e.Came(growth) {
					came[e]++
				}
			}
		}
		for _, e := range chance.Events() {
			if got, want := e.In(f), came[e]/trials; math.Abs(got-want) > 0.005 {
				t.Errorf("%s, %s: stated %.3f, simulated %.3f", h, e, got, want)
			}
		}
	}
}

func TestTheLimitItselfIsNotPassed(t *testing.T) {
	for _, c := range []struct {
		event  chance.Event
		growth float64
		want   bool
	}{
		{chance.Gain, 0, false}, {chance.Gain, 0.001, true},
		{chance.BigGain, 0.1, false}, {chance.BigGain, 0.101, true},
		{chance.BigLoss, -0.1, false}, {chance.BigLoss, -0.101, true}, {chance.BigLoss, 0.5, false},
	} {
		if got := c.event.Came(c.growth); got != c.want {
			t.Errorf("%s at %v: %v", c.event, c.growth, got)
		}
	}
}
