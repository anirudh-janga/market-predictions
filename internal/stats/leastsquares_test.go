package stats_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

func TestLeastSquares(t *testing.T) {
	var x [][]float64
	var y []float64
	for i := range 50 {
		a, b := math.Sin(float64(i)), math.Cos(2*float64(i))
		x, y = append(x, []float64{1, a, b}), append(y, 0.5-2*a+3*b)
	}
	got, err := stats.LeastSquares(x, y)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{0.5, -2, 3} {
		if math.Abs(got[i]-want) > 1e-9 {
			t.Errorf("weight %d = %v, want %v", i, got[i], want)
		}
	}
	for i := range x {
		x[i][2] = 2 * x[i][1]
	}
	if _, err := stats.LeastSquares(x, y); err == nil {
		t.Error("weights were given to two columns that say the same")
	}
	if _, err := stats.LeastSquares(nil, nil); err == nil {
		t.Error("fitted nothing")
	}
}
