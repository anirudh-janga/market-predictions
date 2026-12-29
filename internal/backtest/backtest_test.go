package backtest_test

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

const signal model.Feature = "signal"

var (
	start = domain.MonthOf(1900, time.January)
	never = domain.MonthOf(3000, time.January)
)

// simulate builds overlapping one-year outcomes from monthly returns of effect·signal plus
// noise, where the signal persists from month to month as valuation ratios do.
func simulate(t *testing.T, months int, effect float64, seed uint64) model.History {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 0))
	x, r := make([]float64, months), make([]float64, months)
	for i := range months {
		if i > 0 {
			x[i] = 0.95*x[i-1] + 0.3*rng.NormFloat64()
			r[i] = effect*x[i-1] + rng.NormFloat64()
		}
	}
	var examples []model.Example
	for i := 0; i+12 < months; i++ {
		sum := 0.0
		for _, v := range r[i+1 : i+13] {
			sum += v
		}
		examples = append(examples, example(t, i, x[i], sum/12))
	}
	h, err := model.NewHistory(examples)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func example(t *testing.T, month int, x, outcome float64) model.Example {
	t.Helper()
	return exampleOf(t, "market", month, x, outcome)
}

func exampleOf(t *testing.T, asset string, month int, x, outcome float64) model.Example {
	t.Helper()
	c, err := model.NewCase(asset, map[model.Feature]float64{signal: x})
	if err != nil {
		t.Fatal(err)
	}
	origin := start.Add(month)
	s, err := model.NewSpan(origin, origin.Add(12), origin.Add(12))
	if err != nil {
		t.Fatal(err)
	}
	e, err := model.NewExample(c, s, outcome)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func tilt(t *testing.T) model.Model {
	t.Helper()
	m, err := model.TunedTilt(model.NewCentredTilt("signal", model.Mean{}, signal, model.Either))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func walk(t *testing.T, h model.History, m model.Model) backtest.Track {
	t.Helper()
	track, err := backtest.Walk(context.Background(), h, m, model.Mean{}, 120, never)
	if err != nil {
		t.Fatal(err)
	}
	return track
}

func skill(t *testing.T, track backtest.Track) backtest.Skill {
	t.Helper()
	s, err := track.Skill(domain.OneQuarter, 1)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// The central safeguard: on returns that nothing can forecast, the whole procedure must
// rarely claim skill.
func TestRandomDataYieldsNoSkill(t *testing.T) {
	const trials = 30
	claimed := 0
	for seed := range uint64(trials) {
		s := skill(t, walk(t, simulate(t, 600, 0, seed+1), tilt(t)))
		if s.RSquared() > 0 && s.PValue() < 0.05 {
			claimed++
		}
	}
	if claimed > 3 { // four or more would have a chance of 6% even at exactly one in twenty
		t.Errorf("skill was claimed on random data in %d of %d trials", claimed, trials)
	}
}

func TestRealEffectIsFound(t *testing.T) {
	s := skill(t, walk(t, simulate(t, 900, 0.5, 1), tilt(t)))
	if s.RSquared() < 0.2 || s.PValue() > 0.01 {
		t.Errorf("R² = %.2f, p = %.3f for a strong effect", s.RSquared(), s.PValue())
	}
}

// counter forecasts the number of outcomes it was shown.
type counter struct{}

func (counter) Name() string { return "counter" }
func (counter) Fit(t model.Training) (model.Predictor, error) {
	return count(t.Len()), nil
}

type count float64

func (c count) Predict(model.Case) (float64, error) { return float64(c), nil }

// In month i the outcomes that have ended are those from months 0 to i−12.
func TestEachForecastSeesOnlyFinishedOutcomes(t *testing.T) {
	for _, s := range walk(t, simulate(t, 400, 0, 1), counter{}).Scores() {
		i := s.Origin().Sub(start)
		if seen := s.Forecast().Mean(); seen != float64(i-11) {
			t.Fatalf("month %d saw %v outcomes, want %d", i, seen, i-11)
		}
	}
}

func TestForecastStartsWhenHistorySuffices(t *testing.T) {
	var examples []model.Example
	for i := range 300 {
		examples = append(examples, example(t, i, float64(i), math.Sin(float64(i))))
	}
	h, err := model.NewHistory(examples)
	if err != nil {
		t.Fatal(err)
	}
	// 120 outcomes are known at month 131, so months 131 to 299 are forecast.
	if n := walk(t, h, model.Mean{}).Len(); n != 169 {
		t.Errorf("%d forecasts, want 169", n)
	}
	track, err := backtest.Walk(context.Background(), h, model.Mean{}, model.Mean{}, 120, start.Add(200))
	if err != nil {
		t.Fatal(err)
	}
	if n := track.Len(); n != 58 { // months 131 to 188 end by month 200
		t.Errorf("%d forecasts end by month 200, want 58", n)
	}
}

func TestWindowsSplitDevelopmentFromHoldout(t *testing.T) {
	track := walk(t, simulate(t, 600, 0, 1), model.Mean{})
	cut := start.Add(400)
	development, err := track.EndedBy(cut)
	if err != nil {
		t.Fatal(err)
	}
	holdout, err := track.MadeFrom(cut.Add(1))
	if err != nil {
		t.Fatal(err)
	}
	if lost := track.Len() - development.Len() - holdout.Len(); lost != 12 {
		t.Errorf("%d forecasts straddle the split, want the 12 that overlap it", lost)
	}
	if _, err := track.MadeFrom(never); err == nil {
		t.Error("an empty window was returned as if it could be measured")
	}
}

func TestModelEqualToItsBaselineHasNoSkill(t *testing.T) {
	s := skill(t, walk(t, simulate(t, 400, 0, 1), model.Mean{}))
	if s.RSquared() != 0 || s.PValue() != 1 {
		t.Errorf("R² = %v, p = %v, want 0 and 1", s.RSquared(), s.PValue())
	}
}

func TestLateAssetIsForecastOnceKnown(t *testing.T) {
	var examples []model.Example
	for i := range 300 {
		examples = append(examples, exampleOf(t, "a", i, 0, math.Sin(float64(i))))
		if i >= 200 {
			examples = append(examples, exampleOf(t, "b", i, 0, math.Cos(float64(i))))
		}
	}
	h, err := model.NewHistory(examples)
	if err != nil {
		t.Fatal(err)
	}
	// a: months 131 to 299. b: its first outcome is known at month 212.
	if n := walk(t, h, model.Mean{}).Len(); n != 169+88 {
		t.Errorf("%d forecasts, want 257", n)
	}
}

func TestCalibration(t *testing.T) {
	track := walk(t, simulate(t, 1200, 0, 4), model.Mean{})
	level, err := domain.NewProbability(0.8)
	if err != nil {
		t.Fatal(err)
	}
	if c := track.Coverage(level, track.IntervalFactor(level)); math.Abs(c-0.8) > 0.01 {
		t.Errorf("coverage after fitting the factor = %.3f, want 0.8", c)
	}
	own, constant := track.Brier(1, 0.5)
	if math.Abs(own-0.25) > 1e-9 || math.Abs(constant-0.25) > 1e-9 {
		t.Errorf("Brier scores of the baseline against itself = %v, %v, want 0.25", own, constant)
	}
}
