package verdict

import (
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Group is the forecasts that can be judged together: made alike, over the same time.
type Group struct {
	Horizon         domain.Horizon
	Version, Method string
}

// Tally sums up the judged forecasts of a group. The plain figures are those of the range
// that the average movement gives, for the same shares and days.
type Tally struct {
	Group
	judged              int
	inside, plainInside int
	score, plainScore   float64
}

// Judged returns the number of forecasts judged.
func (t Tally) Judged() int { return t.judged }

// Inside returns the share of outcomes within the range, and within the plain one.
func (t Tally) Inside() (own, plain float64) {
	return float64(t.inside) / float64(t.judged), float64(t.plainInside) / float64(t.judged)
}

// Score returns the mean interval score of the ranges, and of the plain ones, in units of
// return. It rewards ranges that are both narrow and right, so lower is better.
func (t Tally) Score() (own, plain float64) {
	return t.score / float64(t.judged), t.plainScore / float64(t.judged)
}

// Tallies is the record of every group, in the order in which their first forecast came.
type Tallies struct{ groups []Tally }

// Add counts a forecast if it has been judged.
func (t *Tallies) Add(f domain.Forecast, v Verdict) {
	growth, judged := v.Growth()
	if !judged {
		return
	}
	g := Group{f.Horizon(), f.Version(), f.Method()}
	i := slices.IndexFunc(t.groups, func(t Tally) bool { return t.Group == g })
	if i < 0 {
		i = len(t.groups)
		t.groups = append(t.groups, Tally{Group: g})
	}
	one := &t.groups[i]
	one.judged++
	one.score += intervalScore(f.Range(), f.Horizon(), growth)
	one.plainScore += intervalScore(f.Plain(), f.Horizon(), growth)
	if within(f.Range(), f.Horizon(), growth) {
		one.inside++
	}
	if within(f.Plain(), f.Horizon(), growth) {
		one.plainInside++
	}
}

// All returns the tallies.
func (t Tallies) All() []Tally { return slices.Clone(t.groups) }

// within reports whether growth over a horizon lies in an interval of yearly returns.
func within(i domain.Interval, h domain.Horizon, growth float64) bool {
	return h.Total(i.Low()) <= growth && growth <= h.Total(i.High())
}

// intervalScore is that of Gneiting and Raftery (2007): the width, plus a penalty for a miss
// that grows with its size and with the probability claimed.
func intervalScore(i domain.Interval, h domain.Horizon, growth float64) float64 {
	low, high := h.Total(i.Low()), h.Total(i.High())
	miss := max(0, low-growth, growth-high)
	return high - low + 2/(1-i.Level().Float())*miss
}
