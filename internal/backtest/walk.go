// Package backtest replays history: at each past month it fits a model on what was known
// then, records its forecasts, and scores them against what followed.
package backtest

import (
	"context"
	"fmt"
	"runtime"
	"sort"

	"golang.org/x/sync/errgroup"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

// Score is a forecast, the baseline's forecast, and what happened.
type Score struct {
	model.Span
	asset             string
	forecast          model.Forecast
	baseline, outcome float64
}

// Forecast returns the model's forecast.
func (s Score) Forecast() model.Forecast { return s.forecast }

// Baseline returns the baseline's forecast.
func (s Score) Baseline() float64 { return s.baseline }

// Outcome returns what happened.
func (s Score) Outcome() float64 { return s.outcome }

// Track is the record of one model over consecutive months.
type Track struct {
	name   string
	scores []Score // ordered by origin
}

// Name returns the name of the model.
func (t Track) Name() string { return t.name }

// Len returns the number of forecasts.
func (t Track) Len() int { return len(t.scores) }

// Scores returns the forecasts in order of time.
func (t Track) Scores() []Score { return append([]Score(nil), t.scores...) }

// EndedBy keeps the forecasts whose outcome ended by month m. It fails if none did, since
// nothing can be measured on an empty track.
func (t Track) EndedBy(m domain.Month) (Track, error) {
	n := sort.Search(len(t.scores), func(i int) bool { return t.scores[i].End().Sub(m) > 0 })
	return t.part(0, n)
}

// MadeFrom keeps the forecasts made in month m or later. It fails if there are none.
func (t Track) MadeFrom(m domain.Month) (Track, error) {
	n := sort.Search(len(t.scores), func(i int) bool { return t.scores[i].Origin().Sub(m) >= 0 })
	return t.part(n, len(t.scores))
}

func (t Track) part(from, to int) (Track, error) {
	if from >= to {
		return Track{}, fmt.Errorf("%s has no forecasts in this window", t.name)
	}
	return Track{t.name, t.scores[from:to:to]}, nil
}

// Walk makes a forecast in every month of h that has at least minMonths of known history,
// up to the last month whose outcome ended by the given month. Each month fits afresh on
// what was known then, so months are independent and run in parallel.
func Walk(ctx context.Context, h model.History, m, baseline model.Model, minMonths int, endedBy domain.Month) (Track, error) {
	if minMonths < 1 {
		return Track{}, fmt.Errorf("walk %s: at least one month of history is needed", m.Name())
	}
	origins := h.Origins()
	byMonth := make([][]Score, len(origins))
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(runtime.GOMAXPROCS(0))
	for i, origin := range origins {
		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			scores, err := forecastMonth(h, origin, m, baseline, minMonths, endedBy)
			byMonth[i] = scores
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return Track{}, fmt.Errorf("walk %s: %w", m.Name(), err)
	}
	t := Track{name: m.Name()}
	for _, scores := range byMonth {
		t.scores = append(t.scores, scores...)
	}
	if len(t.scores) == 0 {
		return Track{}, fmt.Errorf("walk %s: history is too short for any forecast", m.Name())
	}
	return t, nil
}

func forecastMonth(h model.History, origin domain.Month, m, baseline model.Model, minMonths int, endedBy domain.Month) ([]Score, error) {
	training := h.KnownBy(origin)
	examples := h.At(origin)
	if training.Months() < minMonths || examples[0].End().Sub(endedBy) > 0 {
		return nil, nil
	}
	fitted, err := model.Fit(m, training)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", origin, err)
	}
	reference, err := baseline.Fit(training)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", origin, baseline.Name(), err)
	}
	var scores []Score
	for _, e := range examples {
		if !training.Includes(e.Asset()) {
			continue // the asset is too new for any model to know it
		}
		f, err := fitted.Forecast(e.Case)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", origin, err)
		}
		b, err := reference.Predict(e.Case)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", origin, baseline.Name(), err)
		}
		scores = append(scores, Score{e.Span, e.Asset(), f, b, e.Outcome()})
	}
	return scores, nil
}
