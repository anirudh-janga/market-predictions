// Package verdict settles a forecast with the prices that came after it.
package verdict

import (
	"sort"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

const (
	// staleDays is how old a price may be to stand for a day: enough for a long weekend.
	staleDays = 7
	// waitDays is how long after the due day prices may still arrive.
	waitDays = 31
)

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

// Growth returns the growth of the price over the whole horizon, if the forecast was judged.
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
	if !complete && today.DaysSince(f.Due()) <= waitDays {
		return Verdict{}
	}
	first, okFirst := priceOn(prices, f.Quote().Day())
	last, okLast := priceOn(prices, f.Due())
	if !okFirst || !okLast {
		return Verdict{state: NoPrice}
	}
	growth, h, forecast := last/first-1, f.Horizon(), f.Range() // the range is in yearly returns
	return Verdict{Judged, growth, h.Total(forecast.Low()) <= growth && growth <= h.Total(forecast.High())}
}

// priceOn returns the last price up to a day, if there is one from the week before it.
func priceOn(prices []domain.Quote, day domain.Date) (float64, bool) {
	n := sort.Search(len(prices), func(i int) bool { return prices[i].Day().After(day) })
	if n == 0 || day.DaysSince(prices[n-1].Day()) > staleDays {
		return 0, false
	}
	return prices[n-1].Price().USD(), true
}
