package volatility_test

import (
	"math"
	"slices"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

func TestBlend(t *testing.T) {
	weights := []volatility.Share{{Method: "a", Weight: 0.5}, {Method: "b", Weight: 0.25}, {Method: "c", Weight: 0.25}}
	for name, c := range map[string]struct {
		expected map[string]float64
		want     float64
		shares   []volatility.Share
	}{
		"all":          {map[string]float64{"a": 0.2, "b": 0.4, "c": 0.4}, 0.2 * math.Sqrt2, weights},
		"one missing":  {map[string]float64{"b": 0.1, "c": 0.4}, 0.2, []volatility.Share{{Method: "b", Weight: 0.5}, {Method: "c", Weight: 0.5}}},
		"one unknown":  {map[string]float64{"a": 0.3, "d": 9}, 0.3, []volatility.Share{{Method: "a", Weight: 1}}},
		"none that is": {map[string]float64{"d": 9}, 0, nil},
	} {
		var estimates []domain.Estimate
		for method, v := range c.expected {
			e, err := domain.NewEstimate(method, v)
			if err != nil {
				t.Fatal(err)
			}
			estimates = append(estimates, e)
		}
		got, shares, ok := volatility.Blend(estimates, weights)
		if math.Abs(got-c.want) > 1e-12 || !slices.Equal(shares, c.shares) || ok != (c.shares != nil) {
			t.Errorf("%s: got %v by %v, want %v by %v", name, got, shares, c.want, c.shares)
		}
	}
}
