package study

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// PastMarket returns the average annual log return of US stocks over every period of a
// length that had ended by the last month, oldest first.
func PastMarket(ctx context.Context, src Source, h domain.Horizon, last domain.Month) ([]float64, error) {
	lib, first, _, err := load(ctx, src, MarketSeries()...)
	if err != nil {
		return nil, fmt.Errorf("past market returns: %w", err)
	}
	var out []float64
	for from := first.Add(-1); from.Add(h.Months()).Sub(last) <= 0; from = from.Add(1) {
		if growth, ok := marketGrowth(lib.AsOf(last.End()), from, h.Months()); ok {
			out = append(out, growth...)
		}
	}
	return out, nil
}

// marketGrowth returns the average annual log return over the months that follow from.
func marketGrowth(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
	returns, ok := MarketReturns(r, from.Add(months), months)
	return []float64{logGrowth(returns) * 12 / float64(months)}, ok
}
