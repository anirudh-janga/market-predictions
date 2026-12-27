// Package premium is the table of return premiums under study: groups of US companies that
// are claimed to do better than the market. docs/PREREGISTRATION.md fixes every figure
// here; none may change after a result was seen.
package premium

import "github.com/anirudh-janga/market-predictions/internal/domain"

// Deciles is how many equal groups US companies are sorted into.
const Deciles = 10

// Premium is one claim, with all that is registered about it. The zero Premium is none.
type Premium struct {
	sort       string
	model      string
	rewardsLow bool
	cost       float64
	factor     string
	kept       kept
}

// kept is the share of a portfolio's yearly premium that one company keeps when it is held
// for one, three and five years. It is a judgement, not an estimate.
type kept struct{ one, three, five float64 }

// Three quarters of a yearly ranking's premium is left after each year. A ranking made
// every month keeps half in the first year and nothing after.
var (
	yearly  = kept{1, 0.77, 0.61}
	monthly = kept{1.0 / 2, 1.0 / 6, 1.0 / 10}
)

// The premiums. No ranking of companies is published for the last two, so they are studied
// but not applied to a company.
var (
	Value         = Premium{sort: "value", model: "value", cost: 0.006, factor: "hml", kept: yearly}
	Profitability = Premium{sort: "profitability", model: "profitability", cost: 0.004, factor: "rmw", kept: yearly}
	Investment    = Premium{sort: "investment", model: "investment", rewardsLow: true, cost: 0.012, factor: "cma", kept: yearly}
	Momentum      = Premium{sort: "momentum", model: "momentum", cost: 0.030, factor: "wml", kept: monthly}
	Variance      = Premium{sort: "variance", model: "low-volatility", rewardsLow: true, cost: 0.006}
	Beta          = Premium{sort: "beta", model: "low-beta", rewardsLow: true, cost: 0.006}
)

// All lists every premium in the order in which they are studied.
func All() []Premium { return append(ForCompanies(), Variance, Beta) }

// ForCompanies lists those that can be applied to a single company.
func ForCompanies() []Premium { return []Premium{Value, Profitability, Investment, Momentum} }

// String returns the characteristic by which companies are sorted.
func (p Premium) String() string { return p.sort }

// Model returns the registered name of its forecasting model.
func (p Premium) Model() string { return p.model }

// Cost returns the assumed yearly cost of holding the favoured deciles.
func (p Premium) Cost() float64 { return p.cost }

// Factor returns the regional factor that replicates it, if one is published.
func (p Premium) Factor() (string, bool) { return p.factor, p.factor != "" }

// Score places a decile, from 1 to 10, evenly between -1 and +1, where +1 is always the end
// that the claim expects to win.
func (p Premium) Score(decile int) float64 {
	z := 2*float64(decile-1)/(Deciles-1) - 1
	if p.rewardsLow {
		return -z
	}
	return z
}

// Kept returns the share of the yearly premium that one company keeps over a horizon.
func (p Premium) Kept(h domain.Horizon) float64 {
	switch h {
	case domain.OneYear:
		return p.kept.one
	case domain.ThreeYears:
		return p.kept.three
	default:
		return p.kept.five
	}
}
