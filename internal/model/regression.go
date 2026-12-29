package model

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Regression is a least-squares fit of a constant and any number of features, over all
// assets together. Without features it forecasts the average past outcome.
type Regression struct {
	name     string
	features []Feature
}

// NewRegression describes a regression.
func NewRegression(name string, features ...Feature) Regression { return Regression{name, features} }

// Name implements Model.
func (r Regression) Name() string { return r.name }

// Fit implements Model.
func (r Regression) Fit(t Training) (Predictor, error) { return r.FitLinear(t) }

// FitLinear is Fit for callers that keep the weights.
func (r Regression) FitLinear(t Training) (Linear, error) {
	rows, y := make([][]float64, t.Len()), make([]float64, t.Len())
	for i, e := range t.examples {
		row := make([]float64, len(r.features)+1)
		row[0] = 1
		for j, f := range r.features {
			var err error
			if row[j+1], err = e.Feature(f); err != nil {
				return Linear{}, err
			}
		}
		rows[i], y[i] = row, e.outcome
	}
	weights, err := stats.LeastSquares(rows, y)
	if err != nil {
		return Linear{}, fmt.Errorf("fit %s: %w", r.name, err)
	}
	out := Linear{Constant: weights[0]}
	for j, f := range r.features {
		out.Terms = append(out.Terms, Term{f, weights[j+1]})
	}
	return out, nil
}

// Linear is a fitted regression in a form that can be saved.
type Linear struct {
	Constant float64 `json:"constant"`
	Terms    []Term  `json:"terms"`
}

// Term is the weight of one feature.
type Term struct {
	Feature Feature `json:"feature"`
	Weight  float64 `json:"weight"`
}

// Predict implements Predictor.
func (l Linear) Predict(c Case) (float64, error) {
	sum := l.Constant
	for _, t := range l.Terms {
		x, err := c.Feature(t.Feature)
		if err != nil {
			return 0, err
		}
		sum += t.Weight * x
	}
	return sum, nil
}
