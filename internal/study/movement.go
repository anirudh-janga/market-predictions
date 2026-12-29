package study

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Movement asks how much the US market and each industry will move, compared with their
// past five years.
func Movement(ctx context.Context, src Source, h domain.Horizon) (Study, error) {
	var names []timeline.Name
	for _, asset := range series.DailyAssets() {
		names = append(names, series.DailyVariance(asset))
	}
	lib, _, last, err := load(ctx, src, names...)
	if err != nil {
		return Study{}, fmt.Errorf("volatility study: %w", err)
	}
	market, err := src.Series(ctx, series.DailyVariance(series.DailyMarket))
	if err != nil {
		return Study{}, fmt.Errorf("volatility study: %w", err)
	}
	first, _ := market.Span() // some industries start later
	return Study{
		first: first, last: last, horizon: h, library: lib,
		cases: movementCases,
		outcomes: func(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
			return movementOutcomes(r, from, months), true
		},
	}, nil
}

// PastMovement returns the past of an asset that the models look back on, if it is complete.
func PastMovement(r timeline.Reader, asset string, last domain.Month) (volatility.Past, bool) {
	monthly, ok := r.Window(series.DailyVariance(asset), last, volatility.Months)
	if !ok {
		return volatility.Past{}, false
	}
	past, err := volatility.NewPast(monthly)
	return past, err == nil // an industry that was hardly traded is left out
}

func movementCases(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
	var out []model.Case
	for _, asset := range series.DailyAssets() {
		past, ok := PastMovement(r, asset, t)
		if !ok {
			continue
		}
		c, err := model.NewCase(asset, past.Features())
		if err != nil {
			return nil, false, err
		}
		out = append(out, c)
	}
	return out, len(out) > 0, nil
}

// movementOutcomes returns an outcome for each case of the month, or NaN where the later
// months are incomplete.
func movementOutcomes(r timeline.Reader, from domain.Month, months int) []float64 {
	var out []float64
	for _, asset := range series.DailyAssets() {
		past, ok := PastMovement(r, asset, from)
		if !ok {
			continue
		}
		outcome := math.NaN()
		if later, ok := r.Window(series.DailyVariance(asset), from.Add(months), months); ok {
			outcome = past.Change(later)
		}
		out = append(out, outcome)
	}
	return out
}
