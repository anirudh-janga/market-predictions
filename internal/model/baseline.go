package model

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Zero forecasts zero. For returns measured against the market it is the market return.
type Zero struct{}

// Name implements Model.
func (Zero) Name() string { return "market-return" }

// Fit implements Model.
func (Zero) Fit(Training) (Predictor, error) { return zeroPredictor{}, nil }

type zeroPredictor struct{}

func (zeroPredictor) Predict(Case) (float64, error) { return 0, nil }

// Mean forecasts the average past outcome of the same asset.
type Mean struct{}

// Name implements Model.
func (Mean) Name() string { return "past-mean" }

// Fit implements Model.
func (Mean) Fit(t Training) (Predictor, error) {
	sums, counts := map[string]float64{}, map[string]float64{}
	for _, e := range t.examples {
		sums[e.asset] += e.outcome
		counts[e.asset]++
	}
	for asset := range sums {
		sums[asset] /= counts[asset]
	}
	return meanPredictor(sums), nil
}

type meanPredictor map[string]float64

func (p meanPredictor) Predict(c Case) (float64, error) {
	x, ok := p[c.asset]
	if !ok {
		return 0, fmt.Errorf("no past outcomes for %s", c.asset)
	}
	return x, nil
}

// Line forecasts with a straight line in one feature.
type Line struct{ feature Feature }

// NewLine returns a least-squares line in the feature.
func NewLine(f Feature) Line { return Line{f} }

// Name implements Model.
func (l Line) Name() string { return "line-in-" + string(l.feature) }

// Fit implements Model.
func (l Line) Fit(t Training) (Predictor, error) {
	x, y := make([]float64, t.Len()), make([]float64, t.Len())
	for i, e := range t.examples {
		v, err := e.Feature(l.feature)
		if err != nil {
			return nil, err
		}
		x[i], y[i] = v, e.outcome
	}
	fitted, err := stats.FitLine(x, y)
	if err != nil {
		return nil, err
	}
	return linePredictor{l.feature, fitted}, nil
}

type linePredictor struct {
	feature Feature
	line    stats.Line
}

func (p linePredictor) Predict(c Case) (float64, error) {
	x, err := c.Feature(p.feature)
	return p.line.At(x), err
}
