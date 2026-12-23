package compute

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/chaos"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// persistent returns a series in which each value keeps the given share of the last one.
func persistent(n int, share float64) []float64 {
	rng := rand.New(rand.NewPCG(7, 7))
	x := make([]float64, n)
	for i := 1; i < n; i++ {
		x[i] = share*x[i-1] + rng.NormFloat64()
	}
	return x
}

// logistic returns a chaotic series whose Lyapunov exponent is ln 2.
func logistic(n int) []float64 {
	x := make([]float64, n)
	x[0] = 0.4
	for i := 1; i < n; i++ {
		x[i] = 4 * x[i-1] * (1 - x[i-1])
	}
	return x
}

// changed returns the series with a function applied to each value.
func changed(x []float64, f func(float64) float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = f(v)
	}
	return out
}

func must[T any](t *testing.T) func(T, error) T {
	t.Helper()
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func same(t *testing.T, what string, python, golang float64) {
	t.Helper()
	if math.Abs(python-golang) > 1e-8*max(1, math.Abs(golang)) {
		t.Errorf("%s: Python %v, Go %v", what, python, golang)
	}
}

// TestSameAsGo compares with the Go code behind the published evidence.
func TestSameAsGo(t *testing.T) {
	c, ctx := shared, context.Background()
	for _, x := range [][]float64{
		persistent(400, 0.9), persistent(400, 1), logistic(400),
		changed(persistent(400, 0.7), math.Round), // many equal distances
	} {
		mean := must[MeanTest](t)(c.MeanAboveZero(ctx, MeanInput{x, 12}))
		same(t, "p-value of the mean", mean.PValue, must[float64](t)(stats.MeanAbovePValue(x, 12)))

		reversion := must[Reversion](t)(c.Reversion(ctx, ReversionInput{x}))
		expected := must[stats.Reversion](t)(stats.MeasureReversion(x))
		halfLife, reverts := expected.HalfLife()
		same(t, "persistence", reversion.Persistence, expected.Persistence())
		same(t, "half-life", reversion.HalfLife, halfLife)
		if reversion.Reverts != reverts {
			t.Errorf("reverts: Python %v, Go %v", reversion.Reverts, reverts)
		}

		entropy := must[Entropy](t)(c.PermutationEntropy(ctx, EntropyInput{x, 4}))
		same(t, "entropy", entropy.Entropy, must[float64](t)(chaos.PermutationEntropy(x, 4)))
		boxes := []int{8, 10, 12, 15, 20, 24, 30}
		memory := must[Memory](t)(c.LongMemory(ctx, MemoryInput{x, boxes}))
		same(t, "long memory", memory.Exponent, must[float64](t)(chaos.DFAExponent(x, boxes)))

		nonlinear := must[Nonlinearity](t)(c.Nonlinearity(ctx, NonlinearityInput{x, 3, 13, 10, 6, 19, 1}))
		points := must[chaos.Embedding](t)(chaos.Embed(x, 3, 13))
		same(t, "prediction error", nonlinear.PredictionError, must[float64](t)(points.PredictionError(10)))
		same(t, "Lyapunov exponent", nonlinear.Lyapunov, must[float64](t)(points.LyapunovExponent(6)))
	}
}

func TestSurrogatesLikeGo(t *testing.T) {
	x, count := persistent(300, 0.8), 99
	python := must[Nonlinearity](t)(shared.Nonlinearity(context.Background(), NonlinearityInput{x, 3, 13, 10, 6, count, 1}))
	source := must[*chaos.Surrogates](t)(chaos.NewSurrogates(x, 1))
	misses := make([]float64, count)
	for i := range misses {
		misses[i] = must[float64](t)(must[chaos.Embedding](t)(chaos.Embed(source.Next(), 3, 13)).PredictionError(10))
	}
	if golang := stats.Quantile(misses, 0.5); math.Abs(python.SurrogateError/golang-1) > 0.03 {
		t.Errorf("median surrogate error: Python %v, Go %v", python.SurrogateError, golang)
	}
	if p := must[float64](t)(chaos.LowerRankPValue(python.PredictionError, misses)); math.Abs(python.PValue-p) > 0.2 {
		t.Errorf("p-value: Python %v, Go %v", python.PValue, p)
	}
}

func TestUnitsDoNotMatter(t *testing.T) {
	c, ctx := shared, context.Background()
	x := persistent(400, 0.7)
	dollars := changed(x, func(v float64) float64 { return 5e13 * (1 + 0.03*v) })
	small, large := must[Reversion](t)(c.Reversion(ctx, ReversionInput{x})), must[Reversion](t)(c.Reversion(ctx, ReversionInput{dollars}))
	if math.Abs(small.Statistic-large.Statistic) > 1e-6 || !large.Reverts {
		t.Errorf("reversion in large units: %+v, want %+v", large, small)
	}
	fit := must[Regression](t)(c.Regression(ctx, RegressionInput{x, [][]float64{dollars}, 3}))
	if slope := 1 / (5e13 * 0.03); math.Abs(fit.Coefficients[1]/slope-1) > 1e-6 {
		t.Errorf("slope = %v, want %v", fit.Coefficients[1], slope)
	}
}

func TestReversionNeedsVariationBeforeTheEnd(t *testing.T) {
	x := changed(make([]float64, 41), func(float64) float64 { return 1 })
	x[40] = 0.5
	if got, err := shared.Reversion(context.Background(), ReversionInput{x}); !errors.Is(err, ErrInput) {
		t.Errorf("got %+v, %v; want ErrInput", got, err)
	}
}

func TestRegressionWithoutPredictors(t *testing.T) {
	x := persistent(100, 0)
	got := must[Regression](t)(shared.Regression(context.Background(), RegressionInput{Outcome: x, Lags: 3}))
	same(t, "intercept", got.Coefficients[0], stats.Mean(x))
}

func TestRegressionFindsKnownEffects(t *testing.T) {
	c := shared
	rng := rand.New(rand.NewPCG(1, 2))
	a, b, y := make([]float64, 2000), make([]float64, 2000), make([]float64, 2000)
	for i := range y {
		a[i], b[i] = rng.NormFloat64(), rng.NormFloat64()
		y[i] = 1 + 2*a[i] + rng.NormFloat64()
	}
	got := must[Regression](t)(c.Regression(context.Background(), RegressionInput{y, [][]float64{a, b}, 3}))
	for i, want := range []float64{1, 2, 0} {
		if math.Abs(got.Coefficients[i]-want) > 5*got.StandardErrors[i] {
			t.Errorf("coefficient %d = %v ± %v, want %v", i, got.Coefficients[i], got.StandardErrors[i], want)
		}
	}
	if got.PValues[1] > 1e-6 || math.Abs(got.RSquared-0.8) > 0.05 {
		t.Errorf("p = %v, R² = %v; want a clear effect and about 0.8", got.PValues[1], got.RSquared)
	}
}

func TestVolatilityAndSimulation(t *testing.T) {
	c, ctx := shared, context.Background()
	returns := changed(persistent(240, 0), func(v float64) float64 { return 0.04 * v })
	volatility := must[Volatility](t)(c.Volatility(ctx, VolatilityInput{returns, []int{12, 60}}))
	if len(volatility.Expected) != 2 || math.Abs(volatility.Expected[1]-0.04) > 0.01 {
		t.Errorf("got %+v, want about 0.04", volatility)
	}
	simulation := must[Simulation](t)(c.Simulation(ctx, SimulationInput{returns, 0, 60, 2000, 1}))
	if len(simulation.Bands) != 5 || math.Abs(simulation.Loss-0.5) > 0.1 {
		t.Errorf("got %+v, want five bands and a loss in about half", simulation)
	}
}

// TestShapes compares the fields of each calculation in Go and in Python.
func TestShapes(t *testing.T) {
	expected := map[string][2]any{
		"describe":            {struct{}{}, Description{}},
		"regression":          {RegressionInput{}, Regression{}},
		"mean_above_zero":     {MeanInput{}, MeanTest{}},
		"reversion":           {ReversionInput{}, Reversion{}},
		"permutation_entropy": {EntropyInput{}, Entropy{}},
		"long_memory":         {MemoryInput{}, Memory{}},
		"nonlinearity":        {NonlinearityInput{}, Nonlinearity{}},
		"volatility":          {VolatilityInput{}, Volatility{}},
		"simulation":          {SimulationInput{}, Simulation{}},
	}
	offered := must[Description](t)(shared.Describe(context.Background())).Operations
	if len(offered) != len(expected) {
		t.Errorf("Python offers %d calculations, Go knows %d", len(offered), len(expected))
	}
	for _, op := range offered {
		for i, python := range []string{op.Input, op.Output} {
			var shape any
			if err := json.Unmarshal([]byte(python), &shape); err != nil {
				t.Fatal(err)
			}
			if golang := shapeOf(reflect.TypeOf(expected[op.Name][i])); !reflect.DeepEqual(shape, golang) {
				t.Errorf("%s: Python has %v, Go has %v", op.Name, shape, golang)
			}
		}
	}
}

func shapeOf(t reflect.Type) any {
	switch t.Kind() {
	case reflect.Struct:
		fields := map[string]any{}
		for i := range t.NumField() {
			fields[t.Field(i).Tag.Get("json")] = shapeOf(t.Field(i).Type)
		}
		return fields
	case reflect.Slice:
		return []any{shapeOf(t.Elem())}
	default:
		return map[reflect.Kind]any{reflect.Float64: "float", reflect.Int: "int", reflect.String: "str", reflect.Bool: "bool"}[t.Kind()]
	}
}
