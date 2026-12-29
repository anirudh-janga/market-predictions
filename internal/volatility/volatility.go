// Package volatility describes how much a price has moved, in the figures from which the
// registered models forecast how much it will move next.
package volatility

import (
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Fixed in docs/PREREGISTRATION.md.
const (
	Months    = 60 // that a forecast looks back on
	MinMonths = 24 // for a company with a shorter past
	decay     = 0.53

	tradingDays = 252 // in a year
)

// The features, each ½·log of a recent variance over the average of the whole past.
const (
	weighted    model.Feature = "weighted-average"
	oneMonth    model.Feature = "one-month"
	threeMonths model.Feature = "three-months"
	twelve      model.Feature = "twelve-months"
)

// Baseline expects the average of the past, times a constant.
func Baseline() model.Regression { return model.NewRegression("five-year-average") }

// Models lists the registered models.
func Models() []model.Regression {
	return []model.Regression{
		model.NewRegression("ewma", weighted),
		model.NewRegression("three-windows", oneMonth, threeMonths, twelve),
	}
}

// Past holds the variance of daily log returns in each of the last months, oldest first.
type Past struct{ monthly []float64 }

// NewPast returns the past, or an error if it is too short or a price did not move at all
// in some month, which means that it was hardly traded.
func NewPast(monthly []float64) (Past, error) {
	if n := len(monthly); n < MinMonths || n > Months {
		return Past{}, fmt.Errorf("between %d and %d months of daily prices are needed, not %d", MinMonths, Months, n)
	}
	for _, v := range monthly {
		if !(v > 0) || math.IsInf(v, 0) {
			return Past{}, fmt.Errorf("a month with a variance of %v", v)
		}
	}
	return Past{append([]float64(nil), monthly...)}, nil
}

// OfDays returns the variance of daily log returns, around zero because a day's average is
// too small to matter.
func OfDays(logReturns []float64) float64 {
	sum := 0.0
	for _, r := range logReturns {
		sum += r * r
	}
	return sum / float64(len(logReturns))
}

// Average returns the average daily variance.
func (p Past) Average() float64 { return stats.Mean(p.monthly) }

// Change returns ½·log of the average variance of later months over the past average. It is
// what the models forecast.
func (p Past) Change(later []float64) float64 { return p.against(stats.Mean(later)) }

// Expected returns the yearly standard deviation that a forecast of Change means.
func (p Past) Expected(change float64) float64 {
	return math.Exp(change) * math.Sqrt(p.Average()*tradingDays)
}

// ChangeTo is the inverse of Expected: the change that a yearly standard deviation means.
func (p Past) ChangeTo(yearly float64) float64 { return p.against(yearly * yearly / tradingDays) }

// Features returns what the models learn from.
func (p Past) Features() map[model.Feature]float64 {
	return map[model.Feature]float64{
		weighted:    p.against(p.weighted()),
		oneMonth:    p.against(p.last(1)),
		threeMonths: p.against(p.last(3)),
		twelve:      p.against(p.last(12)),
	}
}

func (p Past) against(variance float64) float64 { return math.Log(variance/p.Average()) / 2 }

func (p Past) last(n int) float64 { return stats.Mean(p.monthly[len(p.monthly)-n:]) }

func (p Past) weighted() float64 {
	sum, weights, w := 0.0, 0.0, 1.0
	for i := len(p.monthly) - 1; i >= 0; i-- {
		sum, weights, w = sum+w*p.monthly[i], weights+w, w*decay
	}
	return sum / weights
}
