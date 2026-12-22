package model

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Regime expects different outcomes when a feature is above its training median than when
// it is below. The difference from the overall mean is shrunk.
type Regime struct {
	name    string
	feature Feature
	shrink  float64
}

// NewRegime returns a two-state model of the feature, with state effects multiplied by
// shrink, from 0 to 1.
func NewRegime(name string, f Feature, shrink float64) (Regime, error) {
	if !(shrink >= 0 && shrink <= 1) {
		return Regime{}, fmt.Errorf("shrinkage must be between 0 and 1, not %v", shrink)
	}
	return Regime{name, f, shrink}, nil
}

// Name implements Model.
func (r Regime) Name() string { return r.name }

// Fit implements Model.
func (r Regime) Fit(t Training) (Predictor, error) {
	x := make([]float64, t.Len())
	for i, e := range t.examples {
		v, err := e.Feature(r.feature)
		if err != nil {
			return nil, err
		}
		x[i] = v
	}
	threshold := stats.Quantile(x, 0.5)
	var high, low []float64
	for i, e := range t.examples {
		if x[i] > threshold {
			high = append(high, e.outcome)
			continue
		}
		low = append(low, e.outcome)
	}
	if len(high) == 0 || len(low) == 0 {
		return nil, fmt.Errorf("feature %s does not separate two states", r.feature)
	}
	overall := stats.Mean(append(append([]float64(nil), high...), low...))
	return regimePredictor{
		feature:   r.feature,
		threshold: threshold,
		high:      overall + r.shrink*(stats.Mean(high)-overall),
		low:       overall + r.shrink*(stats.Mean(low)-overall),
	}, nil
}

type regimePredictor struct {
	feature              Feature
	threshold, high, low float64
}

func (p regimePredictor) Predict(c Case) (float64, error) {
	x, err := c.Feature(p.feature)
	if err != nil {
		return 0, err
	}
	if x > p.threshold {
		return p.high, nil
	}
	return p.low, nil
}

// TunedRegime tunes the shrinkage over the registered settings.
func TunedRegime(name string, f Feature) (Tuned, error) {
	var candidates []Model
	for _, s := range shrinkages() {
		r, err := NewRegime(name, f, s)
		if err != nil {
			return Tuned{}, err
		}
		candidates = append(candidates, r)
	}
	fallback, err := NewRegime(name, f, fallbackShrinkage)
	if err != nil {
		return Tuned{}, err
	}
	return NewTuned(fallback, candidates...)
}
