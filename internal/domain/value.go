// Package domain holds the validated values the rest of the program is built from. A
// value that exists is valid, so nothing downstream checks it again.
package domain

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var tickerPattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,5}([.-][A-Z]{1,2})?$`)

// Ticker is a US exchange symbol such as AAPL or BRK-B. Build one with NewTicker.
type Ticker struct{ s string }

// NewTicker normalises and validates a symbol. Share classes are written with a dash.
func NewTicker(s string) (Ticker, error) {
	n := strings.ToUpper(strings.TrimSpace(s))
	if !tickerPattern.MatchString(n) {
		return Ticker{}, fmt.Errorf("%q is not a US ticker symbol", s)
	}
	return Ticker{strings.ReplaceAll(n, ".", "-")}, nil
}

// String returns the symbol.
func (t Ticker) String() string { return t.s }

// CIK is the number by which the SEC identifies a company.
type CIK struct{ n int }

// ParseCIK reads a CIK with or without leading zeros or a "CIK" prefix.
func ParseCIK(s string) (CIK, error) {
	digits := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(s)), "CIK")
	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil || n == 0 || n > 9_999_999_999 {
		return CIK{}, fmt.Errorf("%q is not a CIK of up to ten digits", s)
	}
	return CIK{int(n)}, nil
}

// String returns the ten-digit form used in SEC addresses.
func (c CIK) String() string { return fmt.Sprintf("%010d", c.n) }

// Price is a positive amount of US dollars per share.
type Price struct{ usd float64 }

// NewPrice returns a price, or an error unless usd is positive and finite.
func NewPrice(usd float64) (Price, error) {
	if !(usd > 0) || math.IsInf(usd, 0) {
		return Price{}, fmt.Errorf("price must be positive and finite, not %v", usd)
	}
	return Price{usd}, nil
}

// USD returns the amount in dollars.
func (p Price) USD() float64 { return p.usd }

// String formats the price to the cent.
func (p Price) String() string { return fmt.Sprintf("$%.2f", p.usd) }

// Probability is a number from 0 to 1.
type Probability struct{ p float64 }

// NewProbability returns p, or an error if it lies outside [0, 1].
func NewProbability(p float64) (Probability, error) {
	if !(p >= 0 && p <= 1) {
		return Probability{}, fmt.Errorf("probability must be between 0 and 1, not %v", p)
	}
	return Probability{p}, nil
}

// Float returns the probability as a number.
func (p Probability) Float() float64 { return p.p }

// String formats the probability as a whole percentage.
func (p Probability) String() string { return fmt.Sprintf("%.0f%%", p.p*100) }

// Interval is a range that should contain the outcome with a stated probability.
type Interval struct {
	low, high float64
	level     Probability
}

// NewInterval returns an interval, or an error unless low <= high and both are finite.
func NewInterval(low, high float64, level Probability) (Interval, error) {
	if !(low <= high) || math.IsInf(low, 0) || math.IsInf(high, 0) {
		return Interval{}, fmt.Errorf("invalid interval from %v to %v", low, high)
	}
	return Interval{low, high, level}, nil
}

// Low returns the lower end.
func (i Interval) Low() float64 { return i.low }

// High returns the upper end.
func (i Interval) High() float64 { return i.high }

// Level returns the probability with which the interval should contain the outcome.
func (i Interval) Level() Probability { return i.level }

// Contains reports whether x lies within the interval, ends included.
func (i Interval) Contains(x float64) bool { return i.low <= x && x <= i.high }

// Quote is the closing price on a day.
type Quote struct {
	day   Date
	price Price
}

// NewQuote pairs a price with its day.
func NewQuote(d Date, p Price) Quote { return Quote{d, p} }

// Day returns the trading day.
func (q Quote) Day() Date { return q.day }

// Price returns the closing price.
func (q Quote) Price() Price { return q.price }

// ErrNotFound means that something asked for by name is not stored.
var ErrNotFound = errors.New("not found")

// Listing is a share of a company under its ticker.
type Listing struct {
	ticker Ticker
	cik    CIK
	name   string
}

// NewListing names the company behind a ticker.
func NewListing(t Ticker, c CIK, name string) Listing { return Listing{t, c, name} }

// Ticker returns the symbol of the share.
func (l Listing) Ticker() Ticker { return l.ticker }

// CIK returns the number the SEC gave the company.
func (l Listing) CIK() CIK { return l.cik }

// Name returns the name of the company.
func (l Listing) Name() string { return l.name }
