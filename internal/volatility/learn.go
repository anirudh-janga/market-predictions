package volatility

import (
	"cmp"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// slowness is how many months of forecasts the starting weights are worth. Fixed in
// docs/PREREGISTRATION.md.
const slowness = 24

// limit bounds how many times better or worse than the first method another can count as.
const limit = 4

// Settled is what the methods expected of a company, and how much its price then moved.
type Settled struct {
	Ticker    domain.Ticker
	Made      domain.Month
	Estimates []domain.Estimate
	Actual    float64 // yearly standard deviation of the daily returns that followed
}

// Learn moves weights from where they start towards the methods that did better than the first
// one, which keeps its weight. The weights returned add up to 1.
func Learn(start []Share, settled []Settled, h domain.Horizon) []Share {
	out := slices.Clone(start)
	total := 0.0
	for i := range out {
		if i > 0 {
			ratio, months := compare(out[i].Method, start[0].Method, settled)
			n := float64(months) / float64(h.Months())
			out[i].Weight *= (slowness + n) / (slowness + n*ratio)
		}
		total += out[i].Weight
	}
	for i := range out {
		out[i].Weight /= total
	}
	return out
}

// pair holds the squared errors of a method and of the reference in the same forecast.
type pair struct {
	made           domain.Month
	ticker         domain.Ticker
	own, reference float64
}

// compare returns the mean error of a method over that of the reference, and the number of
// months in which both had an estimate. A company counts once in a month, and so does a month.
func compare(method, reference string, settled []Settled) (ratio float64, months int) {
	var pairs []pair
	for _, s := range settled {
		own, okOwn := s.squaredError(method)
		base, okBase := s.squaredError(reference)
		if okOwn && okBase {
			pairs = append(pairs, pair{s.Made, s.Ticker, own, base})
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int {
		return cmp.Or(a.made.Sub(b.made), cmp.Compare(a.ticker.String(), b.ticker.String()))
	})
	byCompany := averaged(pairs, func(a, b pair) bool { return a.made == b.made && a.ticker == b.ticker })
	byMonth := averaged(byCompany, func(a, b pair) bool { return a.made == b.made })
	all := averaged(byMonth, func(pair, pair) bool { return true })
	if len(all) == 0 || all[0].reference == 0 {
		return 1, 0
	}
	return min(limit, max(1.0/limit, all[0].own/all[0].reference)), len(byMonth)
}

// averaged returns one pair for each run of pairs that belong together, with their mean errors.
func averaged(pairs []pair, together func(a, b pair) bool) []pair {
	var out []pair
	n := 0.0
	for i, p := range pairs {
		if i == 0 || !together(pairs[i-1], p) {
			out, n = append(out, p), 1
			continue
		}
		n++
		last := &out[len(out)-1]
		last.own += (p.own - last.own) / n
		last.reference += (p.reference - last.reference) / n
	}
	return out
}

func (s Settled) squaredError(method string) (float64, bool) {
	for _, e := range s.Estimates {
		if e.Method() == method {
			miss := math.Log(e.Volatility() / s.Actual)
			return miss * miss, true
		}
	}
	return 0, false
}
