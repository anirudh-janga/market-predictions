package evidence

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/chaos"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Settings of the surrogate test, fixed in docs/PREREGISTRATION.md.
const (
	embedDimension   = 3
	excludeMonths    = 12 // on either side, the twelfth included
	volatilityMonths = 12
	numNeighbours    = 10
	numSurrogates    = 199
	divergeSteps     = 6
)

// testNonlinearity asks whether US market returns, scaled by recent volatility, can be
// forecast from their own past better than linear imitations of them.
func testNonlinearity(ctx context.Context, src study.Source, last domain.Month) (Nonlinear, error) {
	returns, err := scaledReturns(ctx, src, domain.MonthOf(1927, time.July), last)
	if err != nil {
		return Nonlinear{}, fmt.Errorf("nonlinearity test: %w", err)
	}
	predictionError, lyapunov, err := describe(returns)
	if err != nil {
		return Nonlinear{}, fmt.Errorf("nonlinearity test: %w", err)
	}
	surrogates, err := chaos.NewSurrogates(returns, seed)
	if err != nil {
		return Nonlinear{}, fmt.Errorf("nonlinearity test: %w", err)
	}
	errors, exponents := make([]float64, numSurrogates), make([]float64, numSurrogates)
	for i := range numSurrogates {
		if errors[i], exponents[i], err = describe(surrogates.Next()); err != nil {
			return Nonlinear{}, fmt.Errorf("nonlinearity test: surrogate %d: %w", i, err)
		}
	}
	p, err := chaos.LowerRankPValue(predictionError, errors)
	if err != nil {
		return Nonlinear{}, fmt.Errorf("nonlinearity test: %w", err)
	}
	return Nonlinear{
		Months: len(returns), PredictionError: predictionError, SurrogateError: stats.Quantile(errors, 0.5),
		PValue: p, Lyapunov: lyapunov,
		SurrogateRange: [2]float64{stats.Quantile(exponents, 0.025), stats.Quantile(exponents, 0.975)},
	}, nil
}

func describe(x []float64) (predictionError, lyapunov float64, err error) {
	e, err := chaos.Embed(x, embedDimension, excludeMonths+1)
	if err != nil {
		return 0, 0, err
	}
	if predictionError, err = e.PredictionError(numNeighbours); err != nil {
		return 0, 0, err
	}
	lyapunov, err = e.LyapunovExponent(divergeSteps)
	return predictionError, lyapunov, err
}

// scaledReturns divides each log return by the volatility of the twelve months before it.
func scaledReturns(ctx context.Context, src study.Source, first, last domain.Month) ([]float64, error) {
	excess, err := src.Series(ctx, french.FactorSeries("us", "mkt-rf"))
	if err != nil {
		return nil, err
	}
	bills, err := src.Series(ctx, french.FactorSeries("us", "rf"))
	if err != nil {
		return nil, err
	}
	library, err := timeline.NewLibrary(excess, bills)
	if err != nil {
		return nil, err
	}
	n := last.Sub(first) + 1
	returns, ok := study.MarketReturns(library.AsOf(last.End()), last, n+volatilityMonths)
	if !ok {
		return nil, fmt.Errorf("market returns are missing between %s and %s", first, last)
	}
	for i, r := range returns {
		returns[i] = math.Log1p(r)
	}
	out := make([]float64, n)
	for i := range out {
		out[i] = returns[i+volatilityMonths] / stats.StdDev(returns[i:i+volatilityMonths])
	}
	return out, nil
}
