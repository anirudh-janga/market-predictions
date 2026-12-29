package company_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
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
	w.market = map[timeline.Name]map[domain.Month]float64{
		series.MarketExcess: excess, series.Bills: bills,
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
	for _, beta := range []float64{0.25, 1, 2.2} { // about 0.5, 1 and 1.8 once drawn towards 1
		r := risky(t, beta, 0.4)
		for _, h := range domain.Horizons() {
			simulate(t, r, h)
		}
	}
}

func simulate(t *testing.T, r company.Risk, h domain.Horizon) {
	t.Helper()
	level, err := domain.NewProbability(0.8)
	if err != nil {
		t.Fatal(err)
	}
	o, err := company.Forecast(market(t, h), r)
	if err != nil {
		t.Fatal(err)
	}
	interval, err := o.Range(level)
	if err != nil {
		t.Fatal(err)
	}
	const trials = 200_000
	rng := rand.New(rand.NewPCG(2, 2))
	years := h.Years()
	middle := math.Log1p(o.Return())
	var gains, beats, inside, growth, marketGrowth float64
	for range trials {
		shock := 0.10 * rng.NormFloat64()
		total := middle + r.Beta()*shock + r.Own()/math.Sqrt(years)*rng.NormFloat64()
		gains += count(total > 0)
		beats += count(total > 0.06+shock)
		inside += count(interval.Contains(math.Expm1(total)))
		growth += math.Exp(total * years)
		marketGrowth += math.Exp((0.06 + shock) * years)
	}
	for name, c := range map[string]struct{ stated, simulated, tolerance float64 }{
		"chance of a gain":             {o.Gains().Float(), gains / trials, 0.01},
		"chance of beating the market": {o.BeatsMarket().Float(), beats / trials, 0.01},
		"80% range":                    {0.8, inside / trials, 0.01},
		"average growth beside market": {1, growth / marketGrowth, 0.05},
	} {
		if math.Abs(c.stated-c.simulated) > c.tolerance {
			t.Errorf("beta %.1f, %s: %s is %.3f, simulated %.3f", r.Beta(), h, name, c.stated, c.simulated)
		}
	}
}

func count(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Of two companies that moved as much over five years, the one expected to move more must get the
// wider range, and as wide as the method says.
func TestRecentMovementsSetTheWidth(t *testing.T) {
	width := func(recent float64) float64 {
		m := market(t, domain.OneQuarter)
		r := trading(t, recent)
		past, ok := r.Past()
		if !ok {
			t.Fatal("daily prices were not recognised")
		}
		r, scaled := r.Expect(m, "last-month", past.Expected(past.Features()["one-month"]))
		if r.Method() != "last-month" {
			t.Fatalf("method %q", r.Method())
		}
		o, err := company.Forecast(scaled, r)
		if err != nil {
			t.Fatal(err)
		}
		level, err := domain.NewProbability(0.8)
		if err != nil {
			t.Fatal(err)
		}
		i, err := o.Range(level)
		if err != nil {
			t.Fatal(err)
		}
		return math.Log((1 + i.High()) / (1 + i.Low()))
	}
	const sides, z, quarters = 2, 1.2815515655, 4
	near(t, "width after calm", width(0.005), sides*z*0.005*math.Sqrt(252*quarters))
	near(t, "width after wild days", width(0.03), sides*z*0.03*math.Sqrt(252*quarters))
}

// trading is a company whose price moved by 1% a day, and by another size in the last month.
func trading(t *testing.T, recent float64) company.Risk {
	t.Helper()
	w := ordinary()
	usd, days := 100.0, 7*365
	for i := range days {
		day := w.day.AddDays(i - days + 1)
		size := 0.01
		if days-i <= 40 { // more than 21 trading days
			size = recent
		}
		if i%7 > 4 {
			continue // a weekend
		}
		p, err := domain.NewPrice(usd * math.Exp(size*float64(len(w.daily)%2)))
		if err != nil {
			t.Fatal(err)
		}
		w.daily = append(w.daily, domain.NewQuote(day, p))
	}
	excess, bills := map[domain.Month]float64{}, map[domain.Month]float64{}
	for m := lastYear.Add(-83); m.Sub(w.day.Month()) <= 0; m = m.Add(1) {
		excess[m], bills[m] = 0.02*math.Sin(float64(m.Sub(lastYear))), 0.002
	}
	w.market = map[timeline.Name]map[domain.Month]float64{series.MarketExcess: excess, series.Bills: bills}
	r, err := w.mustLook(t).Risk()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestMonthlyPricesAreNotTakenForDailyOnes(t *testing.T) {
	r := risky(t, 1, 0.3)
	if _, ok := r.Past(); ok || r.Method() != company.PastAverage {
		t.Errorf("method %q, and a past of monthly prices: %v", r.Method(), ok)
	}
}
