// Package forecast applies the studied premiums to single companies, each as far as the
// evidence supports it.
package forecast

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/premium"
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
	effects map[claim]float64 // yearly return beyond the market of a portfolio with score +1
	found   evidence.Report
}

// claim is a premium over one horizon.
type claim struct {
	premium premium.Premium
	horizon domain.Horizon
}

// Learn fits the market's past returns and each premium to what was public on a day.
func Learn(ctx context.Context, src study.Source, found evidence.Report, day domain.Date) (Forecaster, error) {
	f := Forecaster{map[domain.Horizon]company.Market{}, map[claim]float64{}, found}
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
	if f.markets[h], err = company.NewMarket(h, past); err != nil {
		return err
	}
	for _, p := range premium.ForCompanies() {
		if f.effects[claim{p, h}], err = effect(ctx, src, p, h, last); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

// effect returns what the premium's registered model expects of a portfolio with score +1.
func effect(ctx context.Context, src study.Source, p premium.Premium, h domain.Horizon, last domain.Month) (float64, error) {
	deciles, err := study.CrossSection(ctx, src, p, h)
	if err != nil {
		return 0, err
	}
	history, err := deciles.History()
	if err != nil {
		return 0, err
	}
	m, err := evidence.PremiumModel(p)
	if err != nil {
		return 0, err
	}
	fitted, err := m.Fit(history.KnownBy(last))
	if err != nil {
		return 0, err
	}
	top, err := model.NewCase("top", map[model.Feature]float64{study.Score: 1})
	if err != nil {
		return 0, err
	}
	return fitted.Predict(top)
}

// Outlook forecasts a company over one horizon from its ranks and its risk.
func (f Forecaster) Outlook(ranks []company.Rank, r company.Risk, h domain.Horizon) (company.Outlook, error) {
	market := f.markets[h]
	if fit, ok := f.found.Volatility(h); ok {
		var err error
		if r, market, err = r.Expect(market, fit.Model, fit.Linear); err != nil {
			return company.Outlook{}, err
		}
	}
	return company.Forecast(market, r, f.views(ranks, h))
}

// Plain is Outlook with a range that follows from the average movement alone. Later it shows
// whether the method in use was worth it.
func (f Forecaster) Plain(ranks []company.Rank, r company.Risk, h domain.Horizon) (company.Outlook, error) {
	return company.Forecast(f.markets[h], r, f.views(ranks, h))
}

func (f Forecaster) views(ranks []company.Rank, h domain.Horizon) []company.View {
	out := make([]company.View, len(ranks))
	for i, rank := range ranks {
		out[i] = f.view(rank, f.found.GradeOf(rank.Premium(), h), h)
	}
	return out
}

// Claimed returns the yearly return beyond the market that a rank would mean over a
// quarter if the claim held, whatever the evidence says.
func (f Forecaster) Claimed(r company.Rank) float64 {
	return f.view(r, evidence.Untested, domain.OneQuarter).Effect()
}

func (f Forecaster) view(r company.Rank, g evidence.Grade, h domain.Horizon) company.View {
	return company.NewView(r, f.effects[claim{r.Premium(), h}], g)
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

// Direction is the way a score or a lean points.
type Direction int

// The directions.
const (
	Down    Direction = -1
	Neither Direction = 0
	Up      Direction = 1
)

// DirectionOf returns where a number from -1 to +1 points. One near 0 is too weak to say.
func DirectionOf(x float64) Direction {
	const weak = 0.2
	switch {
	case x > weak:
		return Up
	case x < -weak:
		return Down
	default:
		return Neither
	}
}
