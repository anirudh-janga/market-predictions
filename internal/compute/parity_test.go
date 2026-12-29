package compute

import (
	"context"
	"encoding/json"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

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
		persistent(400, 0.9), persistent(400, 1),
		changed(persistent(400, 0.7), math.Round),
	} {
		mean := must[MeanTest](t)(c.MeanAboveZero(ctx, MeanInput{x, 12}))
		same(t, "p-value of the mean", mean.PValue, must[float64](t)(stats.MeanAbovePValue(x, 12)))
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
		"describe":        {struct{}{}, Description{}},
		"mean_above_zero": {MeanInput{}, MeanTest{}},
		"volatility":      {VolatilityInput{}, Volatility{}},
		"simulation":      {SimulationInput{}, Simulation{}},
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
