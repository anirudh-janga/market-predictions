package backtest

import (
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Fixed in docs/PREREGISTRATION.md. Blocks are longer than any horizon, because calm and wild
// periods last longer too.
const (
	resamples   = 4999
	blockMonths = 12
)

// Skill says how much better than its baseline a model forecast.
type Skill struct {
	months, blocks   int
	rSquared, pValue float64
}

// Months returns the number of months scored.
func (s Skill) Months() int { return s.months }

// Blocks returns how many separate, non-overlapping outcomes fit in those months.
func (s Skill) Blocks() int { return s.blocks }

// RSquared returns the share of the baseline's squared error that the model removed. It is
// negative when the model did worse.
func (s Skill) RSquared() float64 { return s.rSquared }

// PValue returns the chance of doing this well with no true advantage.
func (s Skill) PValue() float64 { return s.pValue }

// Skill compares the model with its baseline. Months are resampled in
// blocks, because neighbours are not separate evidence.
func (t Track) Skill(h domain.Horizon, seed uint64) (Skill, error) {
	own, base := t.monthlyErrors()
	advantage := make([]float64, len(own))
	for i := range own {
		advantage[i] = base[i] - own[i]
	}
	skill := Skill{
		months:   len(own),
		blocks:   len(own) / h.Months(),
		rSquared: t.RSquared(),
		pValue:   1,
	}
	if slices.Equal(own, base) {
		return skill, nil // a rejected effect leaves the model equal to its baseline
	}
	b, err := stats.NewBootstrap(blockMonths, resamples, seed)
	if err != nil {
		return Skill{}, err
	}
	skill.pValue, err = b.MeanAbovePValue(advantage)
	if err != nil {
		return Skill{}, fmt.Errorf("skill of %s at %s: %w", t.name, h, err)
	}
	return skill, nil
}

// RSquared returns the share of the baseline's squared error that the model removed. Unlike
// Skill it needs no minimum of months, and says nothing about luck.
func (t Track) RSquared() float64 {
	own, base := t.monthlyErrors()
	return 1 - stats.Mean(own)/stats.Mean(base)
}

// Months returns the number of months in which the forecasts were made.
func (t Track) Months() int {
	own, _ := t.monthlyErrors()
	return len(own)
}

// monthlyErrors returns the squared errors of the model and of the baseline, averaged over
// the assets of each month so that a month counts once.
func (t Track) monthlyErrors() (own, base []float64) {
	assets := 0.0
	for i, s := range t.scores {
		if i == 0 || s.Origin() != t.scores[i-1].Origin() {
			own, base, assets = append(own, 0), append(base, 0), 0
		}
		assets++
		last := len(own) - 1
		own[last] += (square(s.outcome-s.forecast.Mean()) - own[last]) / assets
		base[last] += (square(s.outcome-s.baseline) - base[last]) / assets
	}
	return own, base
}

func square(x float64) float64 { return x * x }

// IntervalFactor returns the number by which spreads must be multiplied for intervals of
// the given level to have held that share of these outcomes.
func (t Track) IntervalFactor(level domain.Probability) float64 {
	misses := make([]float64, len(t.scores))
	for i, s := range t.scores {
		misses[i] = math.Abs(s.outcome-s.forecast.Mean()) / s.forecast.Spread()
	}
	return stats.Quantile(misses, level.Float()) / stats.NormalQuantile((1+level.Float())/2)
}

// Coverage returns the share of outcomes inside intervals of the given level, after
// multiplying spreads by factor.
func (t Track) Coverage(level domain.Probability, factor float64) float64 {
	half := factor * stats.NormalQuantile((1+level.Float())/2)
	inside := 0
	for _, s := range t.scores {
		if math.Abs(s.outcome-s.forecast.Mean()) <= half*s.forecast.Spread() {
			inside++
		}
	}
	return float64(inside) / float64(len(t.scores))
}

// BeatRate returns the share of outcomes above the baseline forecast.
func (t Track) BeatRate() float64 {
	beat := 0
	for _, s := range t.scores {
		if s.outcome > s.baseline {
			beat++
		}
	}
	return float64(beat) / float64(len(t.scores))
}

// Brier returns the mean squared error of the model's probability that the outcome beats
// the baseline, and the same for always giving the probability reference. Lower is better.
func (t Track) Brier(factor, reference float64) (own, constant float64) {
	for _, s := range t.scores {
		happened := 0.0
		if s.outcome > s.baseline {
			happened = 1
		}
		p := stats.NormalCDF((s.forecast.Mean() - s.baseline) / (factor * s.forecast.Spread()))
		own += square(p-happened) / float64(len(t.scores))
		constant += square(reference-happened) / float64(len(t.scores))
	}
	return own, constant
}
