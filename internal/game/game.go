// Package game applies game theory to forecasting: how to weigh competing forecasters
// against an opponent that may change its behaviour, and how capital shifts between
// strategies that compete for it.
package game

import (
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Round is one past occasion: what each forecaster said, and what happened.
type Round struct {
	month     domain.Month
	forecasts []float64
	outcome   float64
}

// NewRound records an occasion.
func NewRound(m domain.Month, forecasts []float64, outcome float64) Round {
	return Round{m, slices.Clone(forecasts), outcome}
}

// Forecasters returns how many took part.
func (r Round) Forecasters() int { return len(r.forecasts) }

// EqualWeights returns the same weight for each of n forecasters.
func EqualWeights(n int) []float64 {
	w := make([]float64, n)
	for i := range w {
		w[i] = 1 / float64(n)
	}
	return w
}

// checkRounds returns the number of forecasters, which must not change between rounds.
func checkRounds(past []Round) (int, error) {
	if len(past) == 0 || len(past[0].forecasts) == 0 {
		return 0, fmt.Errorf("weights need past rounds with forecasts")
	}
	n := len(past[0].forecasts)
	for i, r := range past {
		if len(r.forecasts) != n {
			return 0, fmt.Errorf("%s has %d forecasts, expected %d", r.month, len(r.forecasts), n)
		}
		if i > 0 && r.month.Sub(past[i-1].month) < 0 {
			return 0, fmt.Errorf("%s comes after %s", r.month, past[i-1].month)
		}
	}
	return n, nil
}

// Hedge weighs forecasters by the exponential of their past losses (Freund and Schapire,
// 1997). Whatever the outcomes, even if chosen by an opponent, its average loss
// approaches that of the best single forecaster.
type Hedge struct{}

// Name returns the registered name of the model.
func (Hedge) Name() string { return "hedge" }

// Weigh returns weights that sum to one, from rounds in order of time.
func (Hedge) Weigh(past []Round) ([]float64, error) {
	n, err := checkRounds(past)
	if err != nil {
		return nil, err
	}
	losses, largest := make([]float64, n), 0.0
	for _, r := range past {
		for i, f := range r.forecasts {
			loss := (f - r.outcome) * (f - r.outcome)
			losses[i] += loss
			largest = max(largest, loss)
		}
	}
	if largest == 0 {
		return EqualWeights(n), nil
	}
	rate := math.Sqrt(8 * math.Log(float64(n)) / float64(len(past)))
	least, sum := slices.Min(losses), 0.0
	w := make([]float64, n)
	for i, loss := range losses {
		w[i] = math.Exp(-rate * (loss - least) / largest)
		sum += w[i]
	}
	for i := range w {
		w[i] /= sum
	}
	return w, nil
}

// These two settings are fixed in docs/PREREGISTRATION.md.
const (
	regretBlockMonths = 120
	regretGridSteps   = 4 // weights are multiples of 1/4
)

// MinimaxRegret treats each past decade as a move by nature, and picks the weights whose
// worst regret over those moves is smallest. Regret is the error of the mix minus that of
// whichever single forecaster was best in the decade.
type MinimaxRegret struct{}

// Name returns the registered name of the model.
func (MinimaxRegret) Name() string { return "minimax-regret" }

// Weigh returns weights that sum to one, from rounds in order of time.
func (MinimaxRegret) Weigh(past []Round) ([]float64, error) {
	n, err := checkRounds(past)
	if err != nil {
		return nil, err
	}
	blocks := decades(past)
	benchmarks := make([]float64, len(blocks))
	for i, b := range blocks {
		benchmarks[i] = bestSingleError(b, n)
	}
	best := EqualWeights(n)
	lowest := worstRegret(best, blocks, benchmarks)
	for _, w := range weightGrid(n, regretGridSteps) {
		if r := worstRegret(w, blocks, benchmarks); r < lowest {
			best, lowest = w, r
		}
	}
	return best, nil
}

// decades cuts the past into blocks of ten years. The last block absorbs an unfinished
// decade, whose few noisy months would otherwise count as much as a full one.
func decades(past []Round) [][]Round {
	var out [][]Round
	span := past[len(past)-1].month.Sub(past[0].month) + 1
	complete := max(1, span/regretBlockMonths)
	for _, r := range past {
		i := min(r.month.Sub(past[0].month)/regretBlockMonths, complete-1)
		for len(out) <= i {
			out = append(out, nil)
		}
		out[i] = append(out[i], r)
	}
	return slices.DeleteFunc(out, func(b []Round) bool { return len(b) == 0 })
}

func worstRegret(w []float64, blocks [][]Round, benchmarks []float64) float64 {
	worst := math.Inf(-1)
	for i, b := range blocks {
		worst = max(worst, mixError(w, b)-benchmarks[i])
	}
	return worst
}

func mixError(w []float64, rounds []Round) float64 {
	sum := 0.0
	for _, r := range rounds {
		miss := Mix(w, r.forecasts) - r.outcome
		sum += miss * miss
	}
	return sum / float64(len(rounds))
}

func bestSingleError(rounds []Round, n int) float64 {
	best := math.Inf(1)
	for i := range n {
		alone := make([]float64, n)
		alone[i] = 1
		best = min(best, mixError(alone, rounds))
	}
	return best
}

// Mix returns the weighted sum of the values.
func Mix(w, values []float64) float64 {
	sum := 0.0
	for i, x := range values {
		sum += w[i] * x
	}
	return sum
}

// weightGrid returns every way to divide a whole into n weights of steps equal parts.
func weightGrid(n, steps int) [][]float64 {
	if n == 1 {
		return [][]float64{{1}}
	}
	var out [][]float64
	for _, parts := range compositions(n, steps) {
		w := make([]float64, n)
		for i, p := range parts {
			w[i] = float64(p) / float64(steps)
		}
		out = append(out, w)
	}
	return out
}

func compositions(n, total int) [][]int {
	if n == 1 {
		return [][]int{{total}}
	}
	var out [][]int
	for first := 0; first <= total; first++ {
		for _, rest := range compositions(n-1, total-first) {
			out = append(out, append([]int{first}, rest...))
		}
	}
	return out
}

// ReplicatorShares returns how capital is divided between strategies that began equal and
// grew at the rates given by their total log returns. This is the solution of the
// replicator equation with returns as fitness: a strategy gains share exactly when it
// earns more than the average.
func ReplicatorShares(logReturns []float64) []float64 {
	shares, sum := make([]float64, len(logReturns)), 0.0
	if len(logReturns) == 0 {
		return shares
	}
	top := slices.Max(logReturns)
	for i, r := range logReturns {
		shares[i] = math.Exp(r - top)
		sum += shares[i]
	}
	for i := range shares {
		shares[i] /= sum
	}
	return shares
}
