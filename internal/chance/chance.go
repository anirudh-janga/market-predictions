// Package chance works out how likely a forecast makes gains and losses of a given size.
package chance

import (
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Event is something that a share may have done by the time a forecast falls due.
type Event struct {
	name  string
	limit float64 // the growth over the whole horizon that must be passed
	loss  bool    // passed downwards
}

// The events. Ten percent is a round number for a move that people notice.
var (
	Gain    = Event{name: "gain", limit: 0}
	BigGain = Event{name: "gain over 10%", limit: 0.1}
	BigLoss = Event{name: "loss over 10%", limit: -0.1, loss: true}
)

// Events lists all of them, in the order in which to show them.
func Events() []Event { return []Event{Gain, BigGain, BigLoss} }

// String names the event.
func (e Event) String() string { return e.name }

// Came reports whether growth over the whole horizon amounts to the event.
func (e Event) Came(growth float64) bool {
	if e.loss {
		return growth < e.limit
	}
	return growth > e.limit
}

// In returns the probability that a forecast gives the event. A forecast is a bell curve of log
// returns, so its range says where the curve lies and how wide it is.
func (e Event) In(f domain.Forecast) float64 {
	low, high := math.Log1p(f.Range().Low()), math.Log1p(f.Range().High())
	middle := (low + high) / 2
	spread := (high - low) / 2 / stats.NormalQuantile((1+f.Range().Level().Float())/2)
	limit := math.Log1p(e.limit) / f.Horizon().Years()
	if e.loss {
		return stats.NormalCDF((limit - middle) / spread)
	}
	return stats.NormalCDF((middle - limit) / spread)
}
