// Package forecast applies what the studies support to single companies.
package forecast

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/study"
)

// Version names the models behind a forecast. Raise it whenever a change would alter a
// forecast, so that the record can tell them apart.
const Version = "3"

// rangeLevel is the probability with which a forecast's range is meant to hold.
const rangeLevel = 0.8

// Forecaster holds what was learnt from everything public on a day. It serves every
// company.
type Forecaster struct {
	markets map[domain.Horizon]company.Market
	found   evidence.Report
}

// Learn sums up the market's past returns as they were public on a day.
func Learn(ctx context.Context, src study.Source, found evidence.Report, day domain.Date) (Forecaster, error) {
	f := Forecaster{map[domain.Horizon]company.Market{}, found}
	for _, h := range domain.Horizons() {
		if err := f.learn(ctx, src, h, day.LastFullMonth()); err != nil {
			return Forecaster{}, fmt.Errorf("fit models: %w", err)
		}
	}
	return f, nil
}

func (f Forecaster) learn(ctx context.Context, src study.Source, h domain.Horizon, last domain.Month) error {
	past, err := study.PastMarket(ctx, src, h, last)
	if err != nil {
		return err
	}
	f.markets[h], err = company.NewMarket(h, past)
	return err
}

// Outlook forecasts a company over one horizon from its risk.
func (f Forecaster) Outlook(r company.Risk, h domain.Horizon) (company.Outlook, error) {
	market := f.markets[h]
	if fit, ok := f.found.Volatility(h); ok {
		var err error
		if r, market, err = r.Expect(market, fit.Model, fit.Linear); err != nil {
			return company.Outlook{}, err
		}
	}
	return company.Forecast(market, r)
}

// Plain is Outlook with a range that follows from the average movement alone. Later it shows
// whether the method in use was worth it.
func (f Forecaster) Plain(r company.Risk, h domain.Horizon) (company.Outlook, error) {
	return company.Forecast(f.markets[h], r)
}

// Record puts an outlook in the form that is kept for review, beside the plain one.
func Record(t domain.Ticker, day domain.Date, q domain.Quote, o, plain company.Outlook) (domain.Forecast, error) {
	level, err := domain.NewProbability(rangeLevel)
	if err != nil {
		return domain.Forecast{}, err
	}
	i, err := o.Range(level)
	if err != nil {
		return domain.Forecast{}, err
	}
	average, err := plain.Range(level)
	if err != nil {
		return domain.Forecast{}, err
	}
	basis, err := domain.NewBasis(Version, o.Method(), average)
	if err != nil {
		return domain.Forecast{}, err
	}
	return domain.NewForecast(t, day, q, o.Horizon(), basis, o.Return(), i, o.Gains(), o.BeatsMarket())
}
