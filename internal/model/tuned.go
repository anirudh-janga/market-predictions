package model

import "fmt"

// minFitMonths is the least history on which settings are compared. The value is fixed in
// docs/PREREGISTRATION.md.
const minFitMonths = 60

// fallbackShrinkage applies when settings cannot be compared. It and the settings below
// are fixed in docs/PREREGISTRATION.md.
const fallbackShrinkage = 0.5

func shrinkages() []float64 { return []float64{1, 0.75, 0.5, 0.25} }

// Tuned chooses among settings of a model using only its training examples.
type Tuned struct {
	fallback   Model
	candidates []Model
}

// NewTuned returns a model that picks the candidate with the lowest error on the last third
// of the training months. It uses fallback when history is too short to compare them, and
// when no candidate does better than fallback.
func NewTuned(fallback Model, candidates ...Model) (Tuned, error) {
	if len(candidates) == 0 {
		return Tuned{}, fmt.Errorf("tuning %s needs candidates", fallback.Name())
	}
	return Tuned{fallback, candidates}, nil
}

// Name implements Model.
func (t Tuned) Name() string { return t.fallback.Name() }

// Candidates returns the settings under comparison.
func (t Tuned) Candidates() []Model { return append([]Model(nil), t.candidates...) }

// Fit implements Model.
func (t Tuned) Fit(training Training) (Predictor, error) {
	best, err := t.choose(training)
	if err != nil {
		return nil, fmt.Errorf("tune: %w", err)
	}
	return best.Fit(training)
}

func (t Tuned) choose(training Training) (Model, error) {
	fit, score := training.holdBack()
	if fit.Months() < minFitMonths {
		return t.fallback, nil
	}
	best := t.fallback
	lowest, err := trialError(best, fit, score)
	if err != nil {
		return nil, err
	}
	for _, c := range t.candidates {
		mse, err := trialError(c, fit, score)
		if err != nil {
			return nil, err
		}
		if mse < lowest {
			best, lowest = c, mse
		}
	}
	return best, nil
}

func trialError(m Model, fit, score Training) (float64, error) {
	p, err := m.Fit(fit)
	if err != nil {
		return 0, err
	}
	return meanSquaredError(p, score)
}

// TunedTilt tunes the shrinkage of a tilt over the registered settings.
func TunedTilt(t Tilt) (Tuned, error) {
	var candidates []Model
	for _, s := range shrinkages() {
		c, err := t.Shrunk(s)
		if err != nil {
			return Tuned{}, err
		}
		candidates = append(candidates, c)
	}
	fallback, err := t.Shrunk(fallbackShrinkage)
	if err != nil {
		return Tuned{}, err
	}
	return NewTuned(fallback, candidates...)
}
