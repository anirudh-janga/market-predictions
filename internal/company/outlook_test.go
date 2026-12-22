package company_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
)

// risky returns a company whose monthly log price change is beta times the market's plus
// changes of its own with the given yearly volatility.
func risky(t *testing.T, beta, own float64) company.Risk {
	t.Helper()
	w := ordinary()
	rng := rand.New(rand.NewPCG(1, 1))
	price := 50.0
	excess, bills, prices := map[domain.Month]float64{}, map[domain.Month]float64{}, map[domain.Month]float64{}
	for m := lastYear.Add(-83); m.Sub(w.day.Month()) <= 2; m = m.Add(1) {
		market := 0.04 * rng.NormFloat64()
		excess[m], bills[m] = math.Expm1(market)-0.002, 0.002
		price *= math.Exp(beta*market + own/math.Sqrt(12)*rng.NormFloat64())
		prices[m] = price
	}
	w.market = map[string]map[domain.Month]float64{
		french.FactorSeries("us", "mkt-rf"): excess, french.FactorSeries("us", "rf"): bills,
	}
	w.prices = func(m domain.Month) float64 { return prices[m] }
	r, err := w.mustLook(t).Risk()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func market(t *testing.T, h domain.Horizon) company.Market {
	t.Helper()
	m, err := company.NewMarket(h, []float64{0.06 - 0.10, 0.06, 0.06 + 0.10}) // mean 6%, spread 10%
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestRiskIsRecovered(t *testing.T) {
	r := risky(t, 1.6, 0.3)
	if math.Abs(r.Beta()-1.4) > 0.25 { // 1.6 drawn a third of the way to 1
		t.Errorf("beta = %v, want about 1.4", r.Beta())
	}
	if math.Abs(r.Own()-0.3) > 0.08 {
		t.Errorf("own risk = %v, want about 0.3", r.Own())
	}
}

// If a company's outcomes follow the assumptions, the stated chances and range must come
// true as often as stated, and on average it must earn just what the market does.
func TestForecastMatchesSimulation(t *testing.T) {
	r := risky(t, 1, 0.4)
	level, err := domain.NewProbability(0.8)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(2, 2))
	for _, h := range domain.Horizons() {
		o, err := company.Forecast(market(t, h), r, nil)
		if err != nil {
			t.Fatal(err)
		}
		interval, err := o.Range(level)
		if err != nil {
			t.Fatal(err)
		}
		const trials = 200_000
		years := float64(h.Years())
		var gains, beats, inside, growth float64
		for range trials {
			marketLog := 0.06 + 0.10*rng.NormFloat64()
			own := -r.Own()*r.Own()/2 + r.Own()/math.Sqrt(years)*rng.NormFloat64()
			total := marketLog + own
			gains += count(total > 0)
			beats += count(own > 0)
			inside += count(interval.Contains(math.Expm1(total)))
			growth += math.Exp(own * years)
		}
		for name, c := range map[string][2]float64{
			"chance of a gain":               {o.Gains().Float(), gains / trials},
			"chance of beating the market":   {o.BeatsMarket().Float(), beats / trials},
			"80% range":                      {0.8, inside / trials},
			"average growth beyond market's": {1, growth / trials},
		} {
			if math.Abs(c[0]-c[1]) > 0.02 {
				t.Errorf("%s: %s is %.3f, simulated %.3f", h, name, c[0], c[1])
			}
		}
		if o.BeatsMarket().Float() >= 0.5 {
			t.Errorf("%s: a typical share is said to beat the market more often than not", h)
		}
	}
}

func count(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func TestOnlySupportedViewsMoveTheForecast(t *testing.T) {
	r, m := risky(t, 1, 0.3), market(t, domain.OneYear)
	ranks, _ := ordinary().mustLook(t).Ranks()
	views := func(g evidence.Grade) []company.View {
		var out []company.View
		for _, rank := range ranks {
			out = append(out, company.NewView(rank, 0.05, g, domain.OneYear))
		}
		return out
	}
	forecast := func(v []company.View) company.Outlook {
		o, err := company.Forecast(m, r, v)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	plain, failed, proven := forecast(nil), forecast(views(evidence.NotSupported)), forecast(views(evidence.Strong))
	if failed.Return() != plain.Return() || failed.SupportedLean() != 0 {
		t.Error("views without evidence moved the forecast")
	}
	near(t, "lean of all views", failed.SuggestedLean(), (-1.0/9-7.0/9+1-7.0/9)/4)
	near(t, "lean of supported views", proven.SupportedLean(), proven.SuggestedLean())
	// Three full premiums and half of momentum's, averaged over four views.
	effect := 0.05 * (-1.0/9 - 7.0/9 + 1 - 7.0/18) / 4
	near(t, "effect of proven views", math.Log((1+proven.Return())/(1+plain.Return())), effect)
}
