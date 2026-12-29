package study

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// MarketSeries names the series that MarketReturns reads.
func MarketSeries() []timeline.Name {
	return []timeline.Name{series.MarketExcess, series.Bills}
}

// MarketReturns returns the simple monthly returns of the US market, bills included.
func MarketReturns(r timeline.Reader, last domain.Month, months int) ([]float64, bool) {
	excess, okExcess := r.Window(series.MarketExcess, last, months)
	bills, okBills := r.Window(series.Bills, last, months)
	if !okExcess || !okBills {
		return nil, false
	}
	for i := range excess {
		excess[i] += bills[i]
	}
	return excess, true
}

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
