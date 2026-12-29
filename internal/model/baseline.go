package model

import "fmt"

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
