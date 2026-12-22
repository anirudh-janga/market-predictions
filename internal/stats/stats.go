// Package stats holds the statistics used to judge forecasts. Overlapping long-horizon
// outcomes are strongly autocorrelated, so everything that tests a mean here allows for it.
package stats

import (
	"fmt"
	"math"
	"slices"
)

// Mean returns the average of x, or NaN when x is empty.
func Mean(x []float64) float64 {
	sum := 0.0
	for _, v := range x {
		sum += v
	}
	return sum / float64(len(x))
}

// StdDev returns the sample standard deviation, or NaN with fewer than two values.
func StdDev(x []float64) float64 {
	if len(x) < 2 {
		return math.NaN()
	}
	return math.Sqrt(sumSquares(x) / float64(len(x)-1))
}

// sumSquares returns the sum of squared deviations from the mean.
func sumSquares(x []float64) float64 {
	m, sum := Mean(x), 0.0
	for _, v := range x {
		sum += (v - m) * (v - m)
	}
	return sum
}

// varies reports whether x holds different values. Comparing a computed variance with zero
// would not do, because rounding makes it slightly positive for a constant.
func varies(x []float64) bool { return len(x) > 0 && slices.Min(x) != slices.Max(x) }

// Quantile returns the p-quantile of x by linear interpolation, or NaN when x is empty.
func Quantile(x []float64, p float64) float64 {
	if len(x) == 0 || !(p >= 0 && p <= 1) {
		return math.NaN()
	}
	s := slices.Sorted(slices.Values(x))
	pos := p * float64(len(s)-1)
	low := int(pos)
	if low == len(s)-1 {
		return s[low]
	}
	return s[low] + (pos-float64(low))*(s[low+1]-s[low])
}

// NormalCDF returns the probability that a standard normal variable is below z.
func NormalCDF(z float64) float64 { return math.Erfc(-z/math.Sqrt2) / 2 }

// NormalQuantile returns the z below which a standard normal variable falls with
// probability p.
func NormalQuantile(p float64) float64 { return -math.Sqrt2 * math.Erfcinv(2*p) }

// Line is a straight line fitted by least squares.
type Line struct {
	intercept, slope float64
}

// FitLine regresses y on x. It fails when x does not vary, since no slope then exists.
func FitLine(x, y []float64) (Line, error) {
	if len(x) != len(y) || len(x) < 2 {
		return Line{}, fmt.Errorf("cannot fit a line to %d x and %d y values", len(x), len(y))
	}
	if !varies(x) {
		return Line{}, fmt.Errorf("cannot fit a line: x does not vary")
	}
	mx, my, sxy := Mean(x), Mean(y), 0.0
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
	}
	slope := sxy / sumSquares(x)
	return Line{my - slope*mx, slope}, nil
}

// Slope returns the change in y per unit of x.
func (l Line) Slope() float64 { return l.slope }

// At returns the fitted value at x.
func (l Line) At(x float64) float64 { return l.intercept + l.slope*x }

// MeanAbovePValue returns the one-sided Newey-West p-value of the null that the mean of x
// is at most zero, allowing for autocorrelation up to the given lag.
func MeanAbovePValue(x []float64, lags int) (float64, error) {
	n := len(x)
	if lags < 0 || n < 2*(lags+1) {
		return 0, fmt.Errorf("%d values are too few for %d lags", n, lags)
	}
	if !varies(x) {
		return 0, fmt.Errorf("the values do not vary")
	}
	m := Mean(x)
	variance := 0.0
	for lag := 0; lag <= lags; lag++ {
		cov := 0.0
		for i := lag; i < n; i++ {
			cov += (x[i] - m) * (x[i-lag] - m)
		}
		weight := 2 * (1 - float64(lag)/float64(lags+1))
		if lag == 0 {
			weight = 1
		}
		variance += weight * cov / float64(n)
	}
	if !(variance > 0) {
		return 0, fmt.Errorf("the variance of the mean is not positive")
	}
	return 1 - NormalCDF(m/math.Sqrt(variance/float64(n))), nil
}

// Holm adjusts p-values for having run all of the tests, controlling the chance of any
// false finding. Results are in the order given.
func Holm(p []float64) []float64 {
	order := make([]int, len(p))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if p[a] < p[b] {
			return -1
		}
		if p[a] > p[b] {
			return 1
		}
		return a - b
	})
	out, highest := make([]float64, len(p)), 0.0
	for rank, i := range order {
		highest = max(highest, min(1, p[i]*float64(len(p)-rank)))
		out[i] = highest
	}
	return out
}
