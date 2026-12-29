package volatility

import (
	"fmt"
	"math"
)

// Options that end from FirstExpiry to LastExpiry days ahead say something about the next
// quarter. All these days are fixed in docs/PREREGISTRATION.md.
const (
	FirstExpiry = 45
	LastExpiry  = 150

	quarter               = 91
	nearEnough, notTooFar = 60, 120 // that count without one on the other side of a quarter
)

// Expiry is the yearly volatility that options ending on one day imply.
type Expiry struct {
	days   int
	yearly float64
}

// NewExpiry returns the volatility implied up to a number of days ahead.
func NewExpiry(days int, yearly float64) (Expiry, error) {
	if days < 1 || !(yearly > 0) || math.IsInf(yearly, 0) {
		return Expiry{}, fmt.Errorf("a volatility of %v over %d days", yearly, days)
	}
	return Expiry{days, yearly}, nil
}

// total returns the variance up to the expiry, which grows evenly between two of them.
func (e Expiry) total() float64 { return e.yearly * e.yearly * float64(e.days) }

// Implied returns the yearly volatility implied for the next quarter. It reports false if no
// expiry is near enough.
func Implied(expiries []Expiry) (float64, bool) {
	var before, after Expiry // the nearest on each side of a quarter; one of no days is missing
	for _, e := range expiries {
		if e.days <= quarter && e.days >= FirstExpiry && e.days > before.days {
			before = e
		}
		if e.days >= quarter && e.days <= LastExpiry && (after.days == 0 || e.days < after.days) {
			after = e
		}
	}
	switch {
	case before.days == quarter:
		return before.yearly, true
	case before.days > 0 && after.days > 0:
		share := float64(quarter-before.days) / float64(after.days-before.days)
		return math.Sqrt((before.total() + share*(after.total()-before.total())) / quarter), true
	case before.days >= nearEnough:
		return before.yearly, true
	case after.days > 0 && after.days <= notTooFar:
		return after.yearly, true
	}
	return 0, false
}
