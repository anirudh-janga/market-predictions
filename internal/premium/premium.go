// Package premium is the table of return premiums under study: groups of US companies that
// are claimed to do better than the market. docs/PREREGISTRATION.md fixes every figure
// here; none may change after a result was seen.
package premium

// Deciles is how many equal groups US companies are sorted into.
const Deciles = 10

// Premium is one claim, with all that is registered about it. The zero Premium is none.
type Premium struct {
	sort       string
	model      string
	rewardsLow bool
	cost       float64
	factor     string
}

// The premiums. No ranking of companies is published for the last two, so they are studied
// but not applied to a company.
var (
	Value         = Premium{sort: "value", model: "value", cost: 0.006, factor: "hml"}
	Profitability = Premium{sort: "profitability", model: "profitability", cost: 0.004, factor: "rmw"}
	Investment    = Premium{sort: "investment", model: "investment", rewardsLow: true, cost: 0.012, factor: "cma"}
	Momentum      = Premium{sort: "momentum", model: "momentum", cost: 0.030, factor: "wml"}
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
