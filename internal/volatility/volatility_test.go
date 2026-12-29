package volatility_test

import (
	"math"
	"slices"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

func TestFeaturesByHand(t *testing.T) {
	monthly := append(slices.Repeat([]float64{1}, 58), 2, 5) // average 65/60
	past, err := volatility.NewPast(monthly)
	if err != nil {
		t.Fatal(err)
	}
	average := 65.0 / 60
	weight := (1 - math.Pow(0.53, 60)) / (1 - 0.53)
	want := map[model.Feature]float64{
		"one-month": 5, "three-months": 8.0 / 3, "twelve-months": 17.0 / 12,
		"weighted-average": (weight + 4 + 0.53) / weight,
	}
	for f, x := range past.Features() {
		if math.Abs(x-math.Log(want[f]/average)/2) > 1e-12 {
			t.Errorf("%s = %v", f, x)
		}
	}
	if got := past.Change([]float64{4 * average}); math.Abs(got-math.Log(2)) > 1e-12 {
		t.Errorf("four times the variance is a change of %v, want log 2", got)
	}
}

func TestPastsThatSayNothing(t *testing.T) {
	still := slices.Repeat([]float64{1}, 60)
	still[7] = 0
	for name, monthly := range map[string][]float64{
		"too short": slices.Repeat([]float64{1}, 23), "too long": slices.Repeat([]float64{1}, 61), "no movement": still,
	} {
		if _, err := volatility.NewPast(monthly); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
