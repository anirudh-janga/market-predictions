// Package study turns raw series into the examples each registered study learns from. It
// reads every figure through an as-of view: features as of the month a forecast is made,
// outcomes as of the month they were fully published.
package study

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Source provides stored series by name.
type Source interface {
	Series(ctx context.Context, name timeline.Name) (timeline.Series, error)
}

// Study is a question put to the data: which cases to forecast, and how each turned out.
type Study struct {
	first, last domain.Month // the months that have data
	horizon     domain.Horizon
	// The outcome of a forecast made at t runs from t+skip to t+skip+horizon, and is public
	// lag months after that.
	skip, lag int
	cases     func(timeline.Reader, domain.Month) ([]model.Case, bool, error)
	outcomes  func(r timeline.Reader, from domain.Month, months int) ([]float64, bool)
	library   timeline.Library
}

// Horizon returns how far ahead the study forecasts.
func (s Study) Horizon() domain.Horizon { return s.horizon }

// History returns an example for every month in which a forecast could have been made and
// has since been settled.
func (s Study) History() (model.History, error) {
	var examples []model.Example
	for t := s.first; t.Sub(s.last) <= 0; t = t.Add(1) {
		month, err := s.examplesAt(t)
		if err != nil {
			return model.History{}, fmt.Errorf("examples for %s: %w", t, err)
		}
		examples = append(examples, month...)
	}
	return model.NewHistory(examples)
}

func (s Study) examplesAt(t domain.Month) ([]model.Example, error) {
	cases, ok, err := s.CasesAt(t)
	if err != nil || !ok {
		return nil, err
	}
	end := t.Add(s.skip + s.horizon.Months())
	span, err := model.NewSpan(t, end, end.Add(s.lag))
	if err != nil {
		return nil, err
	}
	outcomes, ok := s.outcomes(s.library.AsOf(span.Known().End()), t.Add(s.skip), s.horizon.Months())
	if !ok {
		return nil, nil
	}
	examples := make([]model.Example, len(cases))
	for i, c := range cases {
		if examples[i], err = model.NewExample(c, span, outcomes[i]); err != nil {
			return nil, err
		}
	}
	return examples, nil
}

// CasesAt returns the situations to forecast at the end of month t, with what was public
// then. It reports false when the data needed did not exist.
func (s Study) CasesAt(t domain.Month) ([]model.Case, bool, error) {
	return s.cases(s.library.AsOf(t.End()), t)
}

// load reads the named series and the span of months in which all of them have data.
func load(ctx context.Context, src Source, names ...timeline.Name) (lib timeline.Library, first, last domain.Month, err error) {
	series := make([]timeline.Series, len(names))
	for i, name := range names {
		if series[i], err = src.Series(ctx, name); err != nil {
			return lib, first, last, err
		}
		a, b := series[i].Span()
		if i == 0 || a.Sub(first) > 0 {
			first = a
		}
		if i == 0 || b.Sub(last) > 0 {
			last = b
		}
	}
	lib, err = timeline.NewLibrary(series...)
	return lib, first, last, err
}

// logGrowth returns the total log growth over the window of simple monthly returns.
func logGrowth(returns []float64) float64 {
	sum := 0.0
	for _, r := range returns {
		sum += math.Log1p(r)
	}
	return sum
}
