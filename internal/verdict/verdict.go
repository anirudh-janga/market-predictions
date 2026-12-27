// Package verdict settles a forecast with the prices that came after it.
package verdict

import (
	"math"
	"sort"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// settleDays is how many days before the due day the price that settles a forecast may
// be, and how long after it to wait for prices to arrive before giving up.
const settleDays = 31

// State is how far the settling of a forecast has come.
type State int

// The states.
const (
	Waiting State = iota // the time has not come, or the price may still arrive
	Judged
	NoPrice // due, but without a price
)

// Verdict is what became of a forecast. The zero Verdict is a forecast that waits.
type Verdict struct {
	state  State
	growth float64
	inside bool
}

// State returns how far the settling has come.
func (v Verdict) State() State { return v.state }

// Growth returns the yearly growth of the price, if the forecast was judged.
func (v Verdict) Growth() (float64, bool) { return v.growth, v.state == Judged }

// Inside reports whether the growth was within the range forecast.
func (v Verdict) Inside() bool { return v.inside }

// On settles a forecast with the last price up to its due day, once a later price shows
// that none is missing, so that a verdict does not change afterwards. Prices are those
// known today, oldest first. The price at the start is looked up among them again, because a
// split since then restates it.
func On(f domain.Forecast, prices []domain.Quote, today domain.Date) Verdict {
	if today.Before(f.Due()) {
		return Verdict{}
	}
	complete := len(prices) > 0 && !prices[len(prices)-1].Day().Before(f.Due())
	if !complete && today.DaysSince(f.Due()) <= settleDays {
		return Verdict{}
	}
	first, okFirst := priceOn(prices, f.Quote().Day())
	last, okLast := priceOn(prices, f.Due())
	if !okFirst || !okLast {
		return Verdict{state: NoPrice}
	}
	growth := math.Pow(last/first, 1/float64(f.Horizon().Years())) - 1
	return Verdict{Judged, growth, f.Range().Contains(growth)}
}

// priceOn returns the last price up to a day, if there is one from the month before it.
func priceOn(prices []domain.Quote, day domain.Date) (float64, bool) {
	n := sort.Search(len(prices), func(i int) bool { return prices[i].Day().After(day) })
	if n == 0 || day.DaysSince(prices[n-1].Day()) > settleDays {
		return 0, false
	}
	return prices[n-1].Price().USD(), true
}
