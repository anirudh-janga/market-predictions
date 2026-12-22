package study

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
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

// Market asks what real return US stocks earn after inflation and dividends, from 1871.
func Market(ctx context.Context, src Source, h domain.Horizon) (Study, error) {
	lib, first, last, err := load(ctx, src, shiller.Price, shiller.Dividend, shiller.Earnings, shiller.CPI)
	if err != nil {
		return Study{}, fmt.Errorf("market study: %w", err)
	}
	return Study{
		first: first, last: last, horizon: h, library: lib,
		skip:     1, // prices are monthly averages, so the next month still holds old news
		lag:      earningsLag,
		cases:    marketCases,
		outcomes: realReturn,
	}, nil
}

func marketCases(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
	const years = 4
	prices, ok := r.Window(shiller.Price, t, 12*years+1)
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
	cpi, okCPI := r.At(shiller.CPI, t.Add(-cpiLag))
	earnings, okEarnings := r.Window(shiller.Earnings, t.Add(-earningsLag), decade)
	deflators, okDeflators := r.Window(shiller.CPI, t.Add(-earningsLag), decade)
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

// realReturn returns the average annual log return with dividends reinvested, after
// inflation, over the months that follow from.
func realReturn(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
	end := from.Add(months)
	prices, okPrices := r.Window(shiller.Price, end, months+1)
	dividends, okDividends := r.Window(shiller.Dividend, end, months)
	cpi, okCPI := r.Window(shiller.CPI, end, months+1)
	if !okPrices || !okDividends || !okCPI {
		return nil, false
	}
	sum := -math.Log(cpi[months] / cpi[0])
	for i, d := range dividends {
		sum += math.Log((prices[i+1] + d/12) / prices[i]) // dividends are annual rates
	}
	return []float64{sum * 12 / float64(months)}, true
}
