package backtest

import (
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

// Mix is how a model is averaged with its baseline: the shares that it may have, from small to
// large, and the one it has until enough outcomes are known to choose.
type Mix struct {
	Shares    []float64
	Start     float64
	MinMonths int
}

// Mixed returns the record of the average of the model and its baseline. In each month the
// model has the share that had the least squared error in the forecasts whose outcomes were
// public by then.
func (t Track) Mixed(name string, m Mix) (Track, error) {
	errors := t.mixedErrors(m.Shares)
	out := Track{name: name, scores: slices.Clone(t.scores)}
	for i, s := range out.scores {
		share := m.shareIn(s.Origin(), errors)
		mean := (1-share)*s.baseline + share*s.forecast.Mean()
		f, err := model.NewForecast(mean, s.forecast.Spread())
		if err != nil {
			return Track{}, fmt.Errorf("%s: %w", name, err)
		}
		out.scores[i].forecast = f
	}
	return out, nil
}

// ShareIn returns the share that the model has in a month.
func (t Track) ShareIn(month domain.Month, m Mix) float64 {
	return m.shareIn(month, t.mixedErrors(m.Shares))
}

// monthErrors holds the squared error of each share in a month, averaged over the assets, and
// summed up over that month and all before it.
type monthErrors struct {
	known domain.Month
	total []float64
}

func (t Track) mixedErrors(shares []float64) []monthErrors {
	var out []monthErrors
	before := make([]float64, len(shares))
	for from := 0; from < len(t.scores); {
		to := from
		for to < len(t.scores) && t.scores[to].Origin() == t.scores[from].Origin() {
			to++
		}
		total := slices.Clone(before)
		for i, share := range shares {
			for _, s := range t.scores[from:to] {
				mean := (1-share)*s.baseline + share*s.forecast.Mean()
				total[i] += square(s.outcome-mean) / float64(to-from)
			}
		}
		out = append(out, monthErrors{t.scores[from].Known(), total})
		before, from = total, to
	}
	return out
}

func (m Mix) shareIn(month domain.Month, errors []monthErrors) float64 {
	n, _ := slices.BinarySearchFunc(errors, month, func(e monthErrors, m domain.Month) int {
		return max(-1, min(1, 2*e.known.Sub(m)-1)) // the first that was not yet known
	})
	if n < m.MinMonths || n == 0 {
		return m.Start
	}
	total := errors[n-1].total
	return m.Shares[slices.Index(total, slices.Min(total))] // the smallest share, if several do
}
