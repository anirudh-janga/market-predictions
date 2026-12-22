package model

import (
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Model learns from examples. Every model, baselines included, meets this contract and is
// tested the same way.
type Model interface {
	Name() string
	Fit(Training) (Predictor, error)
}

// Predictor is a fitted model.
type Predictor interface {
	Predict(Case) (float64, error)
}

// Forecast is a normal distribution over the outcome.
type Forecast struct{ mean, spread float64 }

// NewForecast returns a forecast, or an error unless spread is positive.
func NewForecast(mean, spread float64) (Forecast, error) {
	if math.IsNaN(mean) || math.IsInf(mean, 0) || !(spread > 0) || math.IsInf(spread, 0) {
		return Forecast{}, fmt.Errorf("invalid forecast of %v ± %v", mean, spread)
	}
	return Forecast{mean, spread}, nil
}

// Mean returns the central forecast.
func (f Forecast) Mean() float64 { return f.mean }

// Spread returns the standard deviation.
func (f Forecast) Spread() float64 { return f.spread }

// Interval returns the central range holding the outcome with the given probability.
func (f Forecast) Interval(level domain.Probability) (domain.Interval, error) {
	half := f.spread * stats.NormalQuantile((1+level.Float())/2)
	return domain.NewInterval(f.mean-half, f.mean+half, level)
}

// ProbabilityAbove returns the chance of the outcome exceeding x.
func (f Forecast) ProbabilityAbove(x float64) float64 {
	return stats.NormalCDF((f.mean - x) / f.spread)
}

// Fitted is a predictor that also knows how far off it was on its training examples.
type Fitted struct {
	predictor Predictor
	spread    float64
}

// Fit fits m and measures its typical training error.
func Fit(m Model, t Training) (Fitted, error) {
	p, err := m.Fit(t)
	if err != nil {
		return Fitted{}, fmt.Errorf("fit %s: %w", m.Name(), err)
	}
	mse, err := meanSquaredError(p, t)
	if err != nil {
		return Fitted{}, fmt.Errorf("fit %s: %w", m.Name(), err)
	}
	return Fitted{p, math.Sqrt(mse)}, nil
}

// Forecast predicts the outcome of c.
func (f Fitted) Forecast(c Case) (Forecast, error) {
	mean, err := f.predictor.Predict(c)
	if err != nil {
		return Forecast{}, err
	}
	return NewForecast(mean, f.spread)
}

func meanSquaredError(p Predictor, t Training) (float64, error) {
	if t.Len() == 0 {
		return 0, fmt.Errorf("there are no examples to score")
	}
	sum := 0.0
	for _, e := range t.examples {
		x, err := p.Predict(e.Case)
		if err != nil {
			return 0, err
		}
		sum += (e.outcome - x) * (e.outcome - x)
	}
	return sum / float64(t.Len()), nil
}
