package volatility_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

func TestImplied(t *testing.T) {
	type expiry struct {
		days   int
		yearly float64
	}
	for name, c := range map[string]struct {
		expiries []expiry
		want     float64 // 0 for none
	}{
		"the same at every expiry":  {[]expiry{{57, 0.3}, {85, 0.3}, {113, 0.3}}, 0.3},
		"variance grows evenly":     {[]expiry{{61, 0.2}, {121, 0.4}}, math.Sqrt((0.04*61 + (0.16*121-0.04*61)/2) / 91)},
		"the two nearest count":     {[]expiry{{148, 0.9}, {92, 0.4}, {90, 0.4}, {50, 0.1}}, 0.4},
		"exactly a quarter":         {[]expiry{{57, 0.1}, {91, 0.25}, {113, 0.5}}, 0.25},
		"one side, near enough":     {[]expiry{{50, 0.1}, {60, 0.2}}, 0.2},
		"other side, near enough":   {[]expiry{{120, 0.2}, {148, 0.1}}, 0.2},
		"one side, too early":       {[]expiry{{59, 0.2}}, 0},
		"other side, too late":      {[]expiry{{121, 0.2}}, 0},
		"outside what is looked at": {[]expiry{{30, 0.2}, {200, 0.2}}, 0},
		"none":                      {nil, 0},
	} {
		var in []volatility.Expiry
		for _, e := range c.expiries {
			one, err := volatility.NewExpiry(e.days, e.yearly)
			if err != nil {
				t.Fatal(err)
			}
			in = append(in, one)
		}
		got, ok := volatility.Implied(in)
		if ok != (c.want > 0) || math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s: got %v, %t, want %v", name, got, ok, c.want)
		}
	}
	for _, bad := range []expiry{{0, 0.2}, {90, 0}, {90, math.NaN()}, {90, math.Inf(1)}} {
		if _, err := volatility.NewExpiry(bad.days, bad.yearly); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}
