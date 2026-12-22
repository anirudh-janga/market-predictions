package model_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

func lag(i int) model.Feature { return model.Feature(fmt.Sprintf("lag-%d", i)) }

// delayed builds examples whose features are the last four values of x and whose outcome
// is the next one.
func delayed(t *testing.T, x []float64) model.History {
	t.Helper()
	var out []model.Example
	for i := 3; i+1 < len(x); i++ {
		c, err := model.NewCase("a", map[model.Feature]float64{lag(0): x[i], lag(1): x[i-1], lag(2): x[i-2], lag(3): x[i-3]})
		if err != nil {
			t.Fatal(err)
		}
		s, err := model.NewSpan(start.Add(i), start.Add(i+1), start.Add(i+1))
		if err != nil {
			t.Fatal(err)
		}
		e, err := model.NewExample(c, s, x[i+1])
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return history(t, out...)
}

// shareExplained fits on the first 400 values and forecasts the rest.
func shareExplained(t *testing.T, x []float64) float64 {
	t.Helper()
	m, err := model.TunedNeighbours("neighbours", lag(0), lag(1), lag(2), lag(3))
	if err != nil {
		t.Fatal(err)
	}
	h := delayed(t, x)
	p, err := m.Fit(h.KnownBy(start.Add(400)))
	if err != nil {
		t.Fatal(err)
	}
	var misses, outcomes []float64
	for i := 401; i+1 < len(x); i++ {
		e := h.At(start.Add(i))[0]
		got, err := p.Predict(e.Case)
		if err != nil {
			t.Fatal(err)
		}
		misses, outcomes = append(misses, got-e.Outcome()), append(outcomes, e.Outcome())
	}
	ratio := stats.StdDev(misses) / stats.StdDev(outcomes)
	return 1 - ratio*ratio
}

func TestNeighboursForecastChaosButNotNoise(t *testing.T) {
	x := make([]float64, 600)
	x[0] = 0.3
	for i := 1; i < len(x); i++ {
		x[i] = 4 * x[i-1] * (1 - x[i-1])
	}
	if r := shareExplained(t, x); r < 0.95 {
		t.Errorf("explained %.2f of a chaotic map, want nearly all", r)
	}
	rng := rand.New(rand.NewPCG(1, 1))
	for i := range x {
		x[i] = rng.NormFloat64()
	}
	if r := shareExplained(t, x); r > 0.05 {
		t.Errorf("explained %.2f of noise, want nothing", r)
	}
}

func TestRegimeLearnsBothStates(t *testing.T) {
	h := history(t, example(t, "a", 0, 1, 1, 10), example(t, "a", 1, 1, 2, 10),
		example(t, "a", 2, 1, 3, 20), example(t, "a", 3, 1, 4, 20))
	all := h.KnownBy(start.Add(10))
	r, err := model.NewRegime("r", signal, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "high state", predict(t, r, all, newCase(t, "a", 9)), 17.5, 1e-12)
	near(t, "low state", predict(t, r, all, newCase(t, "a", 0)), 12.5, 1e-12)
}

func TestRegimeNeedsTwoStates(t *testing.T) {
	h := history(t, example(t, "a", 0, 1, 5, 1), example(t, "a", 1, 1, 5, 2))
	r, err := model.NewRegime("r", signal, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Fit(h.KnownBy(start.Add(10))); err == nil {
		t.Error("a constant feature gave two states")
	}
}
