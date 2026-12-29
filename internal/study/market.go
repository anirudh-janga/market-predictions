package study

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Features of the market study.
const (
	LogCAPE      model.Feature = "log-cape"
	Volatility12 model.Feature = "volatility-12m"
)

// AnnualReturn names the log price return of the year that ended yearsAgo years ago.
func AnnualReturn(yearsAgo int) model.Feature {
	return model.Feature(fmt.Sprintf("annual-return-%d", yearsAgo))
}

// How long Shiller's figures take to become public, in months.
const (
	cpiLag      = 1
	earningsLag = 6
)

// Market asks what US stocks return, dividends included and before inflation, from 1926.
func Market(ctx context.Context, src Source, h domain.Horizon) (Study, error) {
	names := append(MarketSeries(), series.StockPrice, series.Earnings, series.CPI)
	lib, first, last, err := load(ctx, src, names...)
	if err != nil {
		return Study{}, fmt.Errorf("market study: %w", err)
	}
	return Study{first: first, last: last, horizon: h, library: lib, cases: marketCases, outcomes: marketGrowth}, nil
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

func marketCases(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
	const years = 4
	prices, ok := r.Window(series.StockPrice, t, 12*years+1)
	if !ok {
		return nil, false, nil
	}
	logCAPE, ok := cape(r, t, prices[len(prices)-1])
	if !ok {
		return nil, false, nil
	}
	n := len(prices)
	features := map[model.Feature]float64{
		LogCAPE:      logCAPE,
		Volatility12: stats.StdDev(logChanges(prices[n-13:])),
	}
	for y := range years {
		features[AnnualReturn(y)] = math.Log(prices[n-1-12*y] / prices[n-13-12*y])
	}
	c, err := model.NewCase("us-market", features)
	return []model.Case{c}, true, err
}

// cape returns the log of price over ten years of average earnings, both after inflation.
func cape(r timeline.Reader, t domain.Month, price float64) (float64, bool) {
	const decade = 120
	cpi, okCPI := r.At(series.CPI, t.Add(-cpiLag))
	earnings, okEarnings := r.Window(series.Earnings, t.Add(-earningsLag), decade)
	deflators, okDeflators := r.Window(series.CPI, t.Add(-earningsLag), decade)
	if !okCPI || !okEarnings || !okDeflators {
		return 0, false
	}
	average := 0.0
	for i, e := range earnings {
		average += e / deflators[i] / decade
	}
	return math.Log(price / cpi / average), true
}

func logChanges(levels []float64) []float64 {
	out := make([]float64, len(levels)-1)
	for i := range out {
		out[i] = math.Log(levels[i+1] / levels[i])
	}
	return out
}

// marketGrowth returns the average annual log return over the months that follow from.
func marketGrowth(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
	returns, ok := MarketReturns(r, from.Add(months), months)
	return []float64{logGrowth(returns) * 12 / float64(months)}, ok
}
