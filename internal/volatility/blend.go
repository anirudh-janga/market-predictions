package volatility

import (
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Share is the weight of a method in a blend.
type Share struct {
	Method string
	Weight float64
}

// Blend averages the logs of what the methods expect, by weight, and returns the yearly
// standard deviation with the shares behind it, which add up to 1. The weight of a method
// without an estimate goes to the others in proportion. It reports false if none has one.
func Blend(estimates []domain.Estimate, weights []Share) (float64, []Share, bool) {
	logs, total := 0.0, 0.0
	var used []Share
	for _, w := range weights {
		for _, e := range estimates {
			if e.Method() == w.Method && w.Weight > 0 {
				logs, total = logs+w.Weight*math.Log(e.Volatility()), total+w.Weight
				used = append(used, w)
			}
		}
	}
	if total == 0 {
		return 0, nil, false
	}
	for i := range used {
		used[i].Weight /= total
	}
	return math.Exp(logs / total), used, true
}
