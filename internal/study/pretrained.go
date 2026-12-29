package study

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Summer forecasts the sum of the next steps of each past, each by itself.
type Summer interface {
	SumAhead(ctx context.Context, pasts [][]float64, steps int) ([]float64, error)
}

// batch is how many pasts are sent at once.
const batch = 2000

// question is a past that a pretrained model is asked about.
type question struct {
	asset string
	month domain.Month
	past  []float64
}

// Answers is what a pretrained model said about one asset, to be stored under a name.
type Answers struct {
	Name         timeline.Name
	Observations []timeline.Observation
}

// AskPretrained returns what the model says in every month about each asset, from the past
// known then.
func AskPretrained(ctx context.Context, src Source, m Summer, h domain.Horizon) ([]Answers, error) {
	questions, err := questions(ctx, src)
	if err != nil {
		return nil, err
	}
	said := map[string][]timeline.Observation{}
	for from := 0; from < len(questions); from += batch {
		part := questions[from:min(from+batch, len(questions))]
		pasts := make([][]float64, len(part))
		for i, q := range part {
			pasts[i] = q.past
		}
		sums, err := m.SumAhead(ctx, pasts, h.Months())
		if err != nil {
			return nil, err
		}
		for i, q := range part {
			o, err := q.answer(sums[i], h)
			if err != nil {
				return nil, err
			}
			said[q.asset] = append(said[q.asset], o)
		}
	}
	var out []Answers
	for _, asset := range series.DailyAssets() {
		out = append(out, Answers{series.PretrainedChange(asset, h.Months()), said[asset]})
	}
	return out, nil
}

func (q question) answer(sum float64, h domain.Horizon) (timeline.Observation, error) {
	change, err := volatility.ChangeOf(sum, h.Months())
	if err != nil {
		return timeline.Observation{}, fmt.Errorf("%s in %s: %w", q.asset, q.month, err)
	}
	return timeline.Observe(q.month, change, q.month.End())
}

func questions(ctx context.Context, src Source) ([]question, error) {
	s, err := Movement(ctx, src, domain.OneMonth)
	if err != nil {
		return nil, err
	}
	var out []question
	for t := s.first; t.Sub(s.last) <= 0; t = t.Add(1) {
		known := s.library.AsOf(t.End())
		for _, asset := range series.DailyAssets() {
			if past, ok := PastMovement(known, asset, t); ok {
				out = append(out, question{asset, t, past.Relative()})
			}
		}
	}
	return out, nil
}

// PretrainedMovement is Movement with what AskPretrained returned among the features.
func PretrainedMovement(ctx context.Context, src Source, h domain.Horizon) (Study, error) {
	s, err := Movement(ctx, src, h)
	if err != nil {
		return Study{}, err
	}
	var names []timeline.Name
	for _, asset := range series.DailyAssets() {
		names = append(names, series.DailyVariance(asset), series.PretrainedChange(asset, h.Months()))
	}
	if s.library, _, _, err = load(ctx, src, names...); err != nil {
		return Study{}, fmt.Errorf("volatility study with a pretrained model: %w", err)
	}
	s.cases = func(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
		return pretrainedCases(r, t, h)
	}
	return s, nil
}

func pretrainedCases(r timeline.Reader, t domain.Month, h domain.Horizon) ([]model.Case, bool, error) {
	var out []model.Case
	for _, asset := range series.DailyAssets() {
		past, ok := PastMovement(r, asset, t)
		if !ok {
			continue
		}
		change, ok := r.At(series.PretrainedChange(asset, h.Months()), t)
		if !ok {
			return nil, false, fmt.Errorf("the model was not asked about %s in %s", asset, t)
		}
		c, err := model.NewCase(asset, past.WithPretrained(change))
		if err != nil {
			return nil, false, err
		}
		out = append(out, c)
	}
	return out, len(out) > 0, nil
}
