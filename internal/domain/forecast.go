package domain

import (
	"fmt"
	"slices"
)

// Basis is what a forecast was made with, and what the plain average would have said, so that
// methods can be compared later on the same outcomes.
type Basis struct {
	version, method string
	plain           Interval
	estimates       []Estimate
}

// NewBasis names the version of the models and the method behind the width of the range. The
// plain interval is the one that follows from the average movement. The
// estimates are those of every method that had one, whether or not the range uses it.
func NewBasis(version, method string, plain Interval, estimates ...Estimate) (Basis, error) {
	if version == "" || method == "" {
		return Basis{}, fmt.Errorf("a forecast needs the version (%q) and the method (%q) it was made with", version, method)
	}
	for i, e := range estimates {
		if slices.ContainsFunc(estimates[:i], func(o Estimate) bool { return o.method == e.method }) {
			return Basis{}, fmt.Errorf("a forecast cannot have two estimates by %s", e.method)
		}
	}
	return Basis{version, method, plain, slices.Clone(estimates)}, nil
}

// Forecast is a dated statement about a share, kept to be judged later.
type Forecast struct {
	ticker       Ticker
	horizon      Horizon
	basis        Basis
	quote        Quote
	made         Date
	middle       float64
	interval     Interval
	gains, beats Probability
}

// NewForecast records what was said on a day, given the last price then. The middling
// yearly return must lie inside the interval.
func NewForecast(t Ticker, made Date, q Quote, h Horizon, b Basis, middle float64, i Interval, gains, beats Probability) (Forecast, error) {
	if q.Day().After(made) {
		return Forecast{}, fmt.Errorf("forecast for %s: the price of %s is later than the forecast of %s", t, q.Day(), made)
	}
	if !i.Contains(middle) {
		return Forecast{}, fmt.Errorf("forecast for %s: %v is outside its own interval", t, middle)
	}
	if b.version == "" {
		return Forecast{}, fmt.Errorf("forecast for %s: it does not say what it is based on", t)
	}
	return Forecast{t, h, b, q, made, middle, i, gains, beats}, nil
}

// Ticker returns the share forecast.
func (f Forecast) Ticker() Ticker { return f.ticker }

// Made returns the day of the forecast.
func (f Forecast) Made() Date { return f.made }

// Due returns the day on which the forecast can be judged.
func (f Forecast) Due() Date { return f.made.AddMonths(f.horizon.Months()) }

// Quote returns the last price when the forecast was made.
func (f Forecast) Quote() Quote { return f.quote }

// Horizon returns how far ahead it looks.
func (f Forecast) Horizon() Horizon { return f.horizon }

// Version returns the version of the models that made it.
func (f Forecast) Version() string { return f.basis.version }

// Method returns the method behind the width of its range.
func (f Forecast) Method() string { return f.basis.method }

// Plain returns the interval of yearly returns that follows from the average movement.
func (f Forecast) Plain() Interval { return f.basis.plain }

// Estimates returns what each method expected, in the order in which they were given.
func (f Forecast) Estimates() []Estimate { return slices.Clone(f.basis.estimates) }

// Return returns the middling yearly return.
func (f Forecast) Return() float64 { return f.middle }

// Range returns the interval of yearly returns.
func (f Forecast) Range() Interval { return f.interval }

// Gains returns the probability of a gain.
func (f Forecast) Gains() Probability { return f.gains }

// BeatsMarket returns the probability of doing better than the US market.
func (f Forecast) BeatsMarket() Probability { return f.beats }
