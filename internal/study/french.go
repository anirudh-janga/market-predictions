package study

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Score is the feature of the study of premiums: from -1 to +1, the end expected to win.
const Score model.Feature = "score"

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

// CrossSection asks how much each decile of a premium returns beyond the US market.
func CrossSection(ctx context.Context, src Source, p premium.Premium, h domain.Horizon) (Study, error) {
	names := MarketSeries()
	for d := 1; d <= premium.Deciles; d++ {
		names = append(names, series.Decile(p, d))
	}
	lib, first, last, err := load(ctx, src, names...)
	if err != nil {
		return Study{}, fmt.Errorf("%s study: %w", p, err)
	}
	cases := make([]model.Case, premium.Deciles)
	for i := range cases {
		c, err := model.NewCase(string(names[2+i]), map[model.Feature]float64{Score: p.Score(i + 1)})
		if err != nil {
			return Study{}, fmt.Errorf("%s study: %w", p, err)
		}
		cases[i] = c
	}
	return Study{
		first: first, last: last, horizon: h, library: lib,
		cases: func(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
			_, ok := r.At(names[2], t)
			return cases, ok, nil
		},
		outcomes: func(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
			return excessGrowth(r, names[2:], from, months)
		},
	}, nil
}

// excessGrowth returns each portfolio's average annual log return beyond the market's.
func excessGrowth(r timeline.Reader, portfolios []timeline.Name, from domain.Month, months int) ([]float64, bool) {
	market, ok := MarketReturns(r, from.Add(months), months)
	if !ok {
		return nil, false
	}
	out, benchmark := make([]float64, len(portfolios)), logGrowth(market)
	for i, name := range portfolios {
		returns, ok := r.Window(name, from.Add(months), months)
		if !ok {
			return nil, false
		}
		out[i] = (logGrowth(returns) - benchmark) * 12 / float64(months)
	}
	return out, true
}
