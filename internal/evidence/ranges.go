package evidence

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Range says how well the ranges of return that follow from a volatility model did since
// 2007. It is reported and not graded.
type Range struct {
	Model    string  `json:"model"`
	Months   int     `json:"horizon_months"`
	Outcomes int     `json:"outcomes"`
	Coverage float64 `json:"coverage_of_80pc_range"`
	Score    float64 `json:"mean_interval_score"` // lower is better; in units of return
}

// Fit is a volatility model fitted to all data known, as the program uses it.
type Fit struct {
	Model  string       `json:"model"`
	Months int          `json:"horizon_months"`
	Linear model.Linear `json:"weights"`
}

// addRanges scores the baseline and the supported volatility models at a horizon, and keeps
// their fits.
func (r *Report) addRanges(ctx context.Context, src study.Source, h domain.Horizon) error {
	s, err := study.Movement(ctx, src, h)
	if err != nil {
		return err
	}
	history, err := s.History()
	if err != nil {
		return err
	}
	var names []timeline.Name
	for _, asset := range series.DailyAssets() {
		names = append(names, series.DailyVariance(asset), series.DailyGrowth(asset))
	}
	lib, last, err := library(ctx, src, names)
	if err != nil {
		return err
	}
	for i, m := range append([]model.Regression{volatility.Baseline()}, volatility.Models()...) {
		found, _ := r.Find(m.Name(), h)
		if i > 0 && found.Grade().Weight() == 0 {
			continue
		}
		one, err := scoreRanges(lib, history, m, h, last)
		if err != nil {
			return fmt.Errorf("ranges of %s: %w", m.Name(), err)
		}
		fitted, err := m.FitLinear(history.KnownBy(last))
		if err != nil {
			return err
		}
		r.Ranges = append(r.Ranges, one)
		r.Fits = append(r.Fits, Fit{m.Name(), h.Months(), fitted})
	}
	return nil
}

// scoreRanges fits the model afresh in each month, like the backtest, and compares the range
// it gives for each asset's log return with what followed.
func scoreRanges(lib timeline.Library, history model.History, m model.Regression, h domain.Horizon, last domain.Month) (Range, error) {
	out := Range{Model: m.Name(), Months: h.Months()}
	inside, z := 0, stats.NormalQuantile((1+intervalLevel().Float())/2)
	for t := developmentEnd().Add(1); t.Add(h.Months()).Sub(last) <= 0; t = t.Add(1) {
		fitted, err := m.FitLinear(history.KnownBy(t))
		if err != nil {
			return Range{}, err
		}
		known, later := lib.AsOf(t.End()), lib.AsOf(t.Add(h.Months()).End())
		middle, err := pastGrowth(known, t, h)
		if err != nil {
			return Range{}, err
		}
		for _, e := range history.At(t) {
			past, _ := study.PastMovement(known, e.Asset(), t) // every example has one
			change, err := fitted.Predict(e.Case)
			if err != nil {
				return Range{}, err
			}
			growth, ok := later.Window(series.DailyGrowth(e.Asset()), t.Add(h.Months()), h.Months())
			if !ok {
				continue
			}
			half := z * past.Expected(change) * math.Sqrt(h.Years())
			miss := math.Abs(sum(growth)-middle) - half
			if miss <= 0 {
				inside++
			}
			out.Outcomes++
			out.Score += 2*half + 2/(1-intervalLevel().Float())*max(0, miss)
		}
	}
	if out.Outcomes == 0 {
		return Range{}, fmt.Errorf("there are no outcomes")
	}
	out.Coverage, out.Score = float64(inside)/float64(out.Outcomes), out.Score/float64(out.Outcomes)
	return out, nil
}

// pastGrowth returns the market's average log return so far over a horizon.
func pastGrowth(r timeline.Reader, t domain.Month, h domain.Horizon) (float64, error) {
	total, n := 0.0, 0
	for m := t; ; m = m.Add(-1) {
		x, ok := r.At(series.DailyGrowth(series.DailyMarket), m)
		if !ok {
			break
		}
		total, n = total+x, n+1
	}
	if n == 0 {
		return 0, fmt.Errorf("the market's returns up to %s are missing", t)
	}
	return total / float64(n) * float64(h.Months()), nil
}

func sum(x []float64) float64 { return stats.Mean(x) * float64(len(x)) }
