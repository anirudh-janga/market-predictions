package company_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
)

// steady is a company with seven years of accounts, a price that follows the market
// exactly, and a price-to-earnings ratio of 20 in every month but the last.
func steady() world {
	w := ordinary()
	shares, profits := map[domain.Month]float64{}, map[domain.Month]float64{}
	excess, bills := map[domain.Month]float64{}, map[domain.Month]float64{}
	for m := lastYear.Add(-96); m.Sub(w.day.Month()) < 0; m = m.Add(1) {
		if m.Sub(lastYear)%3 == 0 {
			shares[m] = 10
		}
		if m.Sub(lastYear)%12 == 0 {
			profits[m] = 60
		}
		excess[m], bills[m] = 0.02*math.Sin(float64(m.Sub(lastYear))), 0.003
	}
	w.accounts[sec.Shares], w.accounts[sec.NetIncome] = shares, profits
	w.market = map[string]map[domain.Month]float64{
		french.FactorSeries("us", "mkt-rf"): excess, french.FactorSeries("us", "rf"): bills,
	}
	w.prices = func(m domain.Month) float64 {
		if m.Sub(w.day.Month()) >= 0 {
			return 90
		}
		return 120
	}
	return w
}

func values(t *testing.T, w world, r company.Risk) (prices map[string]float64, missing map[string]error) {
	t.Helper()
	estimates, missing := w.mustLook(t).FairValues(r)
	prices = map[string]float64{}
	for _, e := range estimates {
		prices[e.Model()] = e.Price().USD()
	}
	return prices, missing
}

func TestFairValuesByHand(t *testing.T) {
	w, r := steady(), risky(t, 1, 0.3)
	cost, err := w.mustLook(t).CostOfEquity(r)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "cost of equity", cost, 0.036+0.05*r.Beta())
	got, missing := values(t, w, r)
	if len(missing) > 0 {
		t.Fatalf("missing: %v", missing)
	}
	near(t, "own past P/E", got["own past P/E"], 120)
	unusual := 60 - cost*480
	near(t, "residual income", got["residual income"], (500+unusual*0.62/(1+cost-0.62))/10)
}

// After a split of four for one, prices are restated and old share counts are not.
func TestSplitDoesNotChangeFairValue(t *testing.T) {
	w := steady()
	for m := range w.accounts[sec.Shares] {
		if m.Sub(lastYear.Add(-24)) >= 0 {
			w.accounts[sec.Shares][m] = 40
		}
	}
	equity := map[domain.Month]float64{}
	for m := range w.accounts[sec.NetIncome] {
		equity[m] = 500
	}
	w.accounts[sec.Equity] = equity
	before := w.prices
	w.prices = func(m domain.Month) float64 { return before(m) / 4 }
	got, _ := values(t, w, risky(t, 1, 0.3))
	near(t, "own past P/E", got["own past P/E"], 30)
}

// Twice the shares and twice the book value is a merger paid in shares, not a split.
func TestMergerIsNotTakenForASplit(t *testing.T) {
	w := steady()
	equity := map[domain.Month]float64{}
	for m := range w.accounts[sec.NetIncome] {
		equity[m] = 500
		if m.Sub(lastYear.Add(-24)) >= 0 {
			equity[m] = 1000
		}
	}
	for m := range w.accounts[sec.Shares] {
		if m.Sub(lastYear.Add(-24)) >= 0 {
			w.accounts[sec.Shares][m] = 20
		}
	}
	w.accounts[sec.Equity] = equity
	if _, missing := values(t, w, risky(t, 1, 0.3)); missing[company.PastMultiple] == nil {
		t.Error("past ratios were restated for a merger as if it were a split")
	}
}

func TestModelsThatDoNotFitAreLeftOut(t *testing.T) {
	r := risky(t, 1, 0.3)
	shrunk := steady()
	shrunk.accounts[sec.Equity] = map[domain.Month]float64{lastYear: 70, lastYear.Add(-12): 60} // buybacks
	if _, missing := values(t, shrunk, r); missing["residual income"] == nil {
		t.Error("residual income was used on a book value shrunk by buybacks")
	}
	loss := steady()
	loss.accounts[sec.NetIncome][lastYear] = -5
	if _, missing := values(t, loss, r); missing["own past P/E"] == nil {
		t.Error("a P/E was applied to a loss")
	}
}

func TestTimeToFairValueNeedsEvidence(t *testing.T) {
	called := 0
	for seed := range uint64(100) {
		w, rng := steady(), rand.New(rand.NewPCG(seed, 5))
		path := map[domain.Month]float64{}
		price := 100.0
		for m := lastYear.Add(-83); m.Sub(w.day.Month()) <= 2; m = m.Add(1) {
			price *= math.Exp(0.06 * rng.NormFloat64())
			path[m] = price
		}
		w.prices = func(m domain.Month) float64 { return path[m] }
		if _, ok := w.mustLook(t).TimeToFairValue(); ok {
			called++
		}
	}
	if called > 12 {
		t.Errorf("a wandering price was given a time to fair value in %d of 100 cases", called)
	}
}

func TestAgreement(t *testing.T) {
	got, _ := values(t, steady(), risky(t, 1, 0.3))
	estimates, _ := steady().mustLook(t).FairValues(risky(t, 1, 0.3))
	a, ok := company.Agreement(estimates)
	if !ok {
		t.Fatal("two estimates could not be compared")
	}
	near(t, "agreement", a, max(0, 1-math.Abs(math.Log2(got["own past P/E"]/got["residual income"]))))
	if _, ok := company.Agreement(estimates[:1]); ok {
		t.Error("one estimate agreed with itself")
	}
}
