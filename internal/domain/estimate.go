package domain

import (
	"fmt"
	"math"
)

// Estimate is how much one method expects a price to move: the yearly standard deviation of
// its daily returns.
type Estimate struct {
	method     string
	volatility float64
}

// NewEstimate returns what a method expects, which must be above zero.
func NewEstimate(method string, volatility float64) (Estimate, error) {
	if method == "" || !(volatility > 0) || math.IsInf(volatility, 0) {
		return Estimate{}, fmt.Errorf("method %q cannot expect a volatility of %v", method, volatility)
	}
	return Estimate{method, volatility}, nil
}

// Method returns the name of the method.
func (e Estimate) Method() string { return e.method }

// Volatility returns the yearly standard deviation expected.
func (e Estimate) Volatility() float64 { return e.volatility }
