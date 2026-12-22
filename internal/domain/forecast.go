package domain

import "fmt"

// Forecast is a dated statement about a share, kept to be judged later.
type Forecast struct {
	ticker       Ticker
	horizon      Horizon
	version      string
	quote        Quote
	made         Date
	middle       float64
	interval     Interval
	gains, beats Probability
}

// NewForecast records what was said on a day, given the last price then. The middling
// yearly return must lie inside the interval.
func NewForecast(t Ticker, made Date, q Quote, h Horizon, version string, middle float64, i Interval, gains, beats Probability) (Forecast, error) {
	if q.Day().After(made) {
		return Forecast{}, fmt.Errorf("forecast for %s: the price of %s is later than the forecast of %s", t, q.Day(), made)
	}
	if !i.Contains(middle) {
		return Forecast{}, fmt.Errorf("forecast for %s: %v is outside its own interval", t, middle)
	}
	if version == "" {
		return Forecast{}, fmt.Errorf("forecast for %s: the version of the models is missing", t)
	}
	return Forecast{t, h, version, q, made, middle, i, gains, beats}, nil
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
func (f Forecast) Version() string { return f.version }

// Return returns the middling yearly return.
func (f Forecast) Return() float64 { return f.middle }

// Range returns the interval of yearly returns.
func (f Forecast) Range() Interval { return f.interval }

// Gains returns the probability of a gain.
func (f Forecast) Gains() Probability { return f.gains }

// BeatsMarket returns the probability of doing better than the US market.
func (f Forecast) BeatsMarket() Probability { return f.beats }
