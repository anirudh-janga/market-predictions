package study

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Volatility is what a model of changing volatility expected, by the month in which each
// forecast was made: the log standard deviation of the monthly returns over a horizon.
type Volatility struct {
	expected map[domain.Month]map[domain.Horizon]float64
	failed   int
}

// Failed returns the number of months in which the model did not fit.
func (v Volatility) Failed() int { return v.failed }

// Forecaster returns the standard deviation expected for the monthly returns over each
// number of months, and whether its model fitted.
type Forecaster func(ctx context.Context, returns []float64, months []int) (expected []float64, fitted bool, err error)

// ForecastVolatility asks for a forecast in every month up to the last. The forecaster is
// given only the returns known in that month.
func ForecastVolatility(ctx context.Context, src Source, last domain.Month, forecast Forecaster) (Volatility, error) {
	lib, first, end, err := load(ctx, src, marketSeries()...)
	if err != nil {
		return Volatility{}, fmt.Errorf("volatility forecasts: %w", err)
	}
	out := Volatility{expected: map[domain.Month]map[domain.Horizon]float64{}}
	var months []int
	for _, h := range domain.Horizons() {
		months = append(months, h.Months())
	}
	for t := first.Add(riskMemory - 1); t.Sub(end) <= 0 && t.Sub(last) <= 0; t = t.Add(1) {
		returns, ok := MarketReturns(lib.AsOf(t.End()), t, t.Sub(first)+1)
		if !ok {
			continue
		}
		expected, fitted, err := forecast(ctx, returns, months)
		if err != nil {
			return Volatility{}, fmt.Errorf("volatility forecast in %s: %w", t, err)
		}
		if !fitted {
			out.failed++
		}
		out.expected[t] = map[domain.Horizon]float64{}
		for i, h := range domain.Horizons() {
			out.expected[t][h] = math.Log(expected[i])
		}
	}
	return out, nil
}

// RiskWith is the risk study with the volatility forecasts as a feature.
func RiskWith(ctx context.Context, src Source, h domain.Horizon, v Volatility) (Study, error) {
	s, err := Risk(ctx, src, h)
	if err != nil {
		return Study{}, err
	}
	s.cases = func(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
		returns, ok := MarketReturns(r, t, riskMemory)
		expected, known := v.expected[t][h]
		if !ok || !known {
			return nil, false, nil
		}
		c, err := model.NewCase("us-market", map[model.Feature]float64{
			LogVolatility36: math.Log(stats.StdDev(returns[riskMemory-36:])), ExpectedVolatility: expected,
		})
		return []model.Case{c}, true, err
	}
	return s, nil
}
