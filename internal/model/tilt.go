package model

import (
	"fmt"
	"slices"
)

// Direction is the sign of the effect a hypothesis claims.
type Direction int

// The claims a hypothesis can make about a feature.
const (
	Either   Direction = iota // the effect may have any sign
	Positive                  // a higher feature means a higher outcome
	Negative                  // a higher feature means a lower outcome
)

// allows reports whether an estimated effect agrees with the claim.
func (d Direction) allows(effect float64) bool {
	return d == Either || (d == Positive && effect > 0) || (d == Negative && effect < 0)
}

// Tilt adjusts a base model in proportion to one feature. The effect is estimated across
// all assets on what the base model leaves unexplained, shrunk towards zero, and dropped
// if its sign contradicts the hypothesis.
type Tilt struct {
	name      string
	base      Model
	feature   Feature
	direction Direction
	centred   bool
	shrink    float64
}

// NewTilt describes a tilt whose feature already has a meaningful zero.
func NewTilt(name string, base Model, f Feature, d Direction) Tilt {
	return Tilt{name: name, base: base, feature: f, direction: d, shrink: 1}
}

// NewCentredTilt describes a tilt on how far the feature is from its training average.
func NewCentredTilt(name string, base Model, f Feature, d Direction) Tilt {
	return Tilt{name: name, base: base, feature: f, direction: d, shrink: 1, centred: true}
}

// Shrunk returns the tilt with its effect multiplied by s, from 0 to 1.
func (t Tilt) Shrunk(s float64) (Tilt, error) {
	if !(s >= 0 && s <= 1) {
		return Tilt{}, fmt.Errorf("shrinkage must be between 0 and 1, not %v", s)
	}
	t.shrink = s
	return t, nil
}

// Name implements Model.
func (t Tilt) Name() string { return t.name }

// Fit implements Model.
func (t Tilt) Fit(training Training) (Predictor, error) {
	base, err := t.base.Fit(training)
	if err != nil {
		return nil, fmt.Errorf("base model: %w", err)
	}
	p := tiltPredictor{base: base, feature: t.feature}
	x := make([]float64, training.Len())
	for i, e := range training.examples {
		if x[i], err = e.Feature(t.feature); err != nil {
			return nil, err
		}
		if t.centred {
			p.centre += x[i] / float64(training.Len())
		}
	}
	// Compare values, not a computed variance, which rounding makes positive for a constant.
	if len(x) == 0 || slices.Min(x) == slices.Max(x) {
		return nil, fmt.Errorf("feature %s does not vary", t.feature)
	}
	xx, xy := 0.0, 0.0
	for i, e := range training.examples {
		expected, err := base.Predict(e.Case)
		if err != nil {
			return nil, err
		}
		dx := x[i] - p.centre
		xx += dx * dx
		xy += dx * (e.outcome - expected)
	}
	if effect := xy / xx; t.direction.allows(effect) {
		p.effect = t.shrink * effect
	}
	return p, nil
}

type tiltPredictor struct {
	base           Predictor
	feature        Feature
	centre, effect float64
}

func (p tiltPredictor) Predict(c Case) (float64, error) {
	base, err := p.base.Predict(c)
	if err != nil {
		return 0, err
	}
	x, err := c.Feature(p.feature)
	return base + p.effect*(x-p.centre), err
}
