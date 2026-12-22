package stats

import (
	"fmt"
	"math"
)

// Reversion describes whether, and how fast, a series returns to its average.
type Reversion struct {
	persistence float64
	rejected    bool // whether a random walk is ruled out
}

// dickeyFullerCritical returns the 5% critical value of the Dickey-Fuller test with a
// constant, for n observations (MacKinnon, 2010).
func dickeyFullerCritical(n float64) float64 {
	return -2.86154 - 2.8903/n - 4.234/(n*n) - 40.04/(n*n*n)
}

// MeasureReversion fits x(t+1) = a + ρ·x(t) + noise. Least squares underestimates ρ in
// short samples, which makes a random walk look as if it reverts within months, so the
// estimate is corrected by Kendall's (1954) approximation of the bias, (1+3ρ)/n.
func MeasureReversion(x []float64) (Reversion, error) {
	n := len(x) - 1
	if n < 30 {
		return Reversion{}, fmt.Errorf("%d values are too few to measure reversion", len(x))
	}
	line, err := FitLine(x[:n], x[1:])
	if err != nil {
		return Reversion{}, err
	}
	squares := 0.0
	for i := range n {
		miss := x[i+1] - line.At(x[i])
		squares += miss * miss
	}
	standardError := math.Sqrt(squares / float64(n-2) / sumSquares(x[:n]))
	if !(standardError > 0) {
		return Reversion{}, fmt.Errorf("the series has no noise to test against")
	}
	rho := line.Slope()
	return Reversion{
		persistence: rho + (1+3*rho)/float64(n),
		rejected:    (rho-1)/standardError < dickeyFullerCritical(float64(n)),
	}, nil
}

// Persistence returns the bias-corrected share of a gap from the average that remains
// after one period. At 1 or more there is no reversion.
func (r Reversion) Persistence() float64 { return r.persistence }

// RandomWalkRejected reports whether the Dickey-Fuller test at the 5% level rejects that
// the series wanders without an average to return to.
func (r Reversion) RandomWalkRejected() bool { return r.rejected }

// HalfLife returns how many periods it takes to close half of a gap. It reports false when
// the evidence for reversion is too weak for any figure to mean something.
func (r Reversion) HalfLife() (float64, bool) {
	if !r.rejected || r.persistence >= 1 || r.persistence <= 0 {
		return 0, false
	}
	return math.Log(0.5) / math.Log(r.persistence), true
}
