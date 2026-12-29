package model_test

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

const signal model.Feature = "signal"

var start = domain.MonthOf(1950, time.January)

func newCase(t *testing.T, asset string, x float64) model.Case {
	t.Helper()
	c, err := model.NewCase(asset, map[model.Feature]float64{signal: x})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func example(t *testing.T, asset string, month, horizon int, x, outcome float64) model.Example {
	t.Helper()
	origin := start.Add(month)
	span, err := model.NewSpan(origin, origin.Add(horizon), origin.Add(horizon))
	if err != nil {
		t.Fatal(err)
	}
	e, err := model.NewExample(newCase(t, asset, x), span, outcome)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func history(t *testing.T, examples ...model.Example) model.History {
	t.Helper()
	h, err := model.NewHistory(examples)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// linear builds outcomes of intercept + effect·x plus noise.
func linear(t *testing.T, n int, intercept, effect, noise float64) model.History {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	var out []model.Example
	for i := range n {
		x := rng.NormFloat64()
		out = append(out, example(t, "a", i, 12, x, intercept+effect*x+noise*rng.NormFloat64()))
	}
	return history(t, out...)
}

func predict(t *testing.T, m model.Model, training model.Training, c model.Case) float64 {
	t.Helper()
	p, err := m.Fit(training)
	if err != nil {
		t.Fatal(err)
	}
	x, err := p.Predict(c)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tolerance) {
		t.Errorf("%s = %v, want %v ± %v", name, got, want, tolerance)
	}
}

func TestTrainingHoldsOnlyKnownOutcomes(t *testing.T) {
	h := linear(t, 100, 0, 1, 0)
	if n := h.KnownBy(start.Add(11)).Len(); n != 0 {
		t.Errorf("%d outcomes were known before the first year ended", n)
	}
	if n := h.KnownBy(start.Add(12)).Len(); n != 1 {
		t.Errorf("%d outcomes were known when the first year ended, want 1", n)
	}
}

func TestSpanMustRunForward(t *testing.T) {
	for _, s := range [][3]int{{5, 5, 6}, {5, 4, 6}, {5, 8, 7}} {
		if _, err := model.NewSpan(start.Add(s[0]), start.Add(s[1]), start.Add(s[2])); err == nil {
			t.Errorf("span %v was accepted", s)
		}
	}
}

func TestRegressionRecoversTheEffect(t *testing.T) {
	all := linear(t, 400, 0.5, 2, 0.1).KnownBy(start.Add(500))
	near(t, "forecast", predict(t, model.NewRegression("r", signal), all, newCase(t, "a", 1)), 2.5, 0.05)
}

func TestWithoutFeaturesItIsTheAverage(t *testing.T) {
	h := history(t, example(t, "a", 0, 12, 0, 1), example(t, "a", 1, 12, 0, 3))
	near(t, "mean", predict(t, model.NewRegression("mean"), h.KnownBy(start.Add(50)), newCase(t, "a", 0)), 2, 1e-12)
}

func TestForecast(t *testing.T) {
	f, err := model.NewForecast(0.1, 0.2)
	if err != nil {
		t.Fatal(err)
	}
	level, err := domain.NewProbability(0.8)
	if err != nil {
		t.Fatal(err)
	}
	i, err := f.Interval(level)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "upper end", i.High(), 0.1+0.2*1.281552, 1e-6)
	near(t, "even chance", f.ProbabilityAbove(0.1), 0.5, 1e-12)
	if _, err := model.NewForecast(0, 0); err == nil {
		t.Error("a forecast without uncertainty was accepted")
	}
}

func TestConstantFeatureIsRejected(t *testing.T) {
	var examples []model.Example
	for i := range 137 { // the average of 137 copies of 0.1 is not exactly 0.1
		examples = append(examples, example(t, "a", i, 1, 0.1, math.Sin(float64(i))))
	}
	if _, err := model.NewRegression("r", signal).Fit(history(t, examples...).KnownBy(start.Add(200))); err == nil {
		t.Error("an effect was fitted to a constant feature")
	}
}

func TestOrderOfExamplesDoesNotMatter(t *testing.T) {
	late, err := model.NewSpan(start, start.Add(12), start.Add(14))
	if err != nil {
		t.Fatal(err)
	}
	a, err := model.NewExample(newCase(t, "a", 0), late, 1)
	if err != nil {
		t.Fatal(err)
	}
	b := example(t, "b", 0, 12, 0, 1)
	history(t, a, b)
	history(t, b, a)
}
