package verdict

import (
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/chance"
	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// After sums up what prices did after the opinions with one lean.
type After struct {
	lean                     string
	waiting, judged, noPrice int
	gained                   int
	growth                   float64 // sum over the opinions judged
}

// Lean returns the lean that the opinions share.
func (a After) Lean() string { return a.lean }

// Waiting returns the number of opinions whose time has not come.
func (a After) Waiting() int { return a.waiting }

// NoPrice returns the number of opinions that are due but cannot be judged.
func (a After) NoPrice() int { return a.noPrice }

// Judged returns the number of opinions judged.
func (a After) Judged() int { return a.judged }

// Outcome returns the share of opinions after which the price rose, and its mean growth. It
// reports false if none has been judged.
func (a After) Outcome() (gained, growth float64, ok bool) {
	if a.judged == 0 {
		return 0, 0, false
	}
	return float64(a.gained) / float64(a.judged), a.growth / float64(a.judged), true
}

// Opinions is the record of the opinions of agents, by lean.
type Opinions struct{ leans []After }

// NewOpinions returns a record without opinions.
func NewOpinions() Opinions {
	var o Opinions
	for _, l := range domain.Leans() {
		o.leans = append(o.leans, After{lean: l})
	}
	return o
}

// Add settles an opinion with the prices known today, oldest first, and counts it.
func (r Opinions) Add(o domain.Opinion, prices []domain.Quote, today domain.Date) {
	one := &r.leans[slices.IndexFunc(r.leans, func(a After) bool { return a.lean == o.Lean() })]
	state, growth := settle(o.Made(), o.Due(), prices, today)
	switch state {
	case Judged:
		one.judged++
		one.growth += growth
		if chance.Gain.Came(growth) {
			one.gained++
		}
	case NoPrice:
		one.noPrice++
	default:
		one.waiting++
	}
}

// ByLean returns the record of each lean, in the order of domain.Leans.
func (r Opinions) ByLean() []After { return slices.Clone(r.leans) }
