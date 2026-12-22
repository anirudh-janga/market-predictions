// Package chaos estimates properties of nonlinear time series: predictability, memory and
// sensitivity to starting conditions.
//
// These estimators return a number for any input, noise included. A value means something
// only next to the same estimate on surrogate data, for which see Surrogates.
package chaos

import (
	"fmt"
	"math"
	"slices"
)

// Embedding turns a series into points made of successive values, so that points near each
// other are moments when the series behaved alike.
type Embedding struct {
	series  []float64
	dim     int
	theiler int
}

// Embed builds points of dim successive values. Points fewer than theiler steps apart are
// never treated as neighbours, because they are close in time and not only in behaviour.
func Embed(series []float64, dim, theiler int) (Embedding, error) {
	if dim < 1 || theiler < 1 {
		return Embedding{}, fmt.Errorf("dimension %d and exclusion window %d must be positive", dim, theiler)
	}
	if len(series) < dim+2*theiler+1 {
		return Embedding{}, fmt.Errorf("%d values are too few to embed in %d dimensions", len(series), dim)
	}
	if err := checkFinite(series); err != nil {
		return Embedding{}, err
	}
	return Embedding{slices.Clone(series), dim, theiler}, nil
}

// checkFinite guards the estimators, all of which would turn a missing value into a
// believable number: every comparison with NaN is false.
func checkFinite(x []float64) error {
	for i, v := range x {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("value %d is %v", i, v)
		}
	}
	return nil
}

// size returns the number of points that have a following value.
func (e Embedding) size() int { return len(e.series) - e.dim }

func (e Embedding) squaredDistance(i, j int) float64 {
	sum := 0.0
	for d := range e.dim {
		diff := e.series[i+d] - e.series[j+d]
		sum += diff * diff
	}
	return sum
}

// neighbour is a point and its squared distance from the point of interest.
type neighbour struct {
	index    int
	distance float64
}

// nearest returns up to k points closest to point i, nearest first.
func (e Embedding) nearest(i, k int) []neighbour {
	best := make([]neighbour, 0, k+1)
	for j := range e.size() {
		if j > i-e.theiler && j < i+e.theiler {
			continue
		}
		d := e.squaredDistance(i, j)
		if len(best) == k && d >= best[k-1].distance {
			continue
		}
		at, _ := slices.BinarySearchFunc(best, d, func(n neighbour, d float64) int {
			if n.distance <= d {
				return -1
			}
			return 1
		})
		best = slices.Insert(best, at, neighbour{j, d})
		best = best[:min(len(best), k)]
	}
	return best
}

// PredictionError forecasts each next value as the average of what followed the k nearest
// points, and returns the mean squared error.
func (e Embedding) PredictionError(k int) (float64, error) {
	if k < 1 || k > e.size()-2*e.theiler {
		return 0, fmt.Errorf("cannot use %d neighbours among %d points", k, e.size())
	}
	total := 0.0
	for i := range e.size() {
		forecast, near := 0.0, e.nearest(i, k)
		for _, n := range near {
			forecast += e.series[n.index+e.dim]
		}
		miss := e.series[i+e.dim] - forecast/float64(len(near))
		total += miss * miss
	}
	return total / float64(e.size()), nil
}

// LyapunovExponent estimates how fast nearby points separate, per step, by the method of
// Rosenstein, Collins and De Luca (1993): the slope of the mean log distance between each
// point and its nearest neighbour over the following steps. Positive values are necessary
// for chaos and far from sufficient: noise gives them too.
func (e Embedding) LyapunovExponent(steps int) (float64, error) {
	if steps < 2 || steps >= e.size()-2*e.theiler {
		return 0, fmt.Errorf("cannot follow %d steps among %d points", steps, e.size())
	}
	sums, counts := make([]float64, steps), make([]int, steps)
	for i := range e.size() {
		near := e.nearest(i, 1)
		if len(near) == 0 {
			continue
		}
		j := near[0].index
		for s := 0; s < steps && max(i, j)+s < e.size(); s++ {
			if d := e.squaredDistance(i+s, j+s); d > 0 {
				sums[s] += math.Log(d) / 2
				counts[s]++
			}
		}
	}
	x, y := make([]float64, steps), make([]float64, steps)
	for s := range steps {
		if counts[s] == 0 {
			return 0, fmt.Errorf("no separate points remain after %d steps", s)
		}
		x[s], y[s] = float64(s), sums[s]/float64(counts[s])
	}
	return slope(x, y), nil
}
