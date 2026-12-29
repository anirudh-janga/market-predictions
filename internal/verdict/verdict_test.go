package verdict_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/chance"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/verdict"
)

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func quote(t *testing.T, day string, usd float64) domain.Quote {
	t.Helper()
	return domain.NewQuote(must[domain.Date](t)(domain.ParseDate(day)), must[domain.Price](t)(domain.NewPrice(usd)))
}

// average is the basis of a forecast by the plain average, whose range is -20% to +30%.
func average(t *testing.T, level domain.Probability) domain.Basis {
	t.Helper()
	plain := must[domain.Interval](t)(domain.NewInterval(-0.2, 0.3, level))
	return must[domain.Basis](t)(domain.NewBasis("1", "past-average", plain))
}

// year is a horizon of forecasts kept from before, which are still judged.
func year(t *testing.T) domain.Horizon {
	t.Helper()
	return must[domain.Horizon](t)(domain.ParseHorizon(12))
}

func TestVerdicts(t *testing.T) {
	half := must[domain.Probability](t)(domain.NewProbability(0.5))
	made := quote(t, "2020-06-30", 100)
	f := must[domain.Forecast](t)(domain.NewForecast(
		must[domain.Ticker](t)(domain.NewTicker("EXM")), made.Day(), made, year(t), average(t, half), 0.05,
		must[domain.Interval](t)(domain.NewInterval(-0.1, 0.2, half)), half, half))
	for name, c := range map[string]struct {
		today  string
		later  []domain.Quote
		state  verdict.State
		growth float64
		inside bool
	}{
		"before it is due":              {"2021-06-29", []domain.Quote{quote(t, "2021-06-29", 110)}, verdict.Waiting, 0, false},
		"due, price not yet in":         {"2021-07-15", []domain.Quote{quote(t, "2021-06-29", 110)}, verdict.Waiting, 0, false},
		"inside the range":              {"2021-06-30", []domain.Quote{quote(t, "2021-06-30", 110)}, verdict.Judged, 0.1, true},
		"outside the range":             {"2021-06-30", []domain.Quote{quote(t, "2021-06-30", 50)}, verdict.Judged, -0.5, false},
		"a later price does not matter": {"2021-07-02", []domain.Quote{quote(t, "2021-06-29", 110), quote(t, "2021-07-02", 1)}, verdict.Judged, 0.1, true},
		"last price just before":        {"2021-09-01", []domain.Quote{quote(t, "2021-06-23", 110)}, verdict.Judged, 0.1, true},
		"last price too long before":    {"2021-09-01", []domain.Quote{quote(t, "2021-06-20", 110)}, verdict.NoPrice, 0, false},
	} {
		got := verdict.On(f, append([]domain.Quote{made}, c.later...), must[domain.Date](t)(domain.ParseDate(c.today)))
		growth, judged := got.Growth()
		if got.State() != c.state || judged != (c.state == verdict.Judged) || got.Inside() != c.inside || math.Abs(growth-c.growth) > 1e-9 {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// The price at which a forecast was made must not settle it when no later one is known.
func TestTheFirstPriceDoesNotSettleAMonth(t *testing.T) {
	half := must[domain.Probability](t)(domain.NewProbability(0.5))
	made := quote(t, "2020-06-30", 100)
	f := must[domain.Forecast](t)(domain.NewForecast(
		must[domain.Ticker](t)(domain.NewTicker("EXM")), made.Day(), made, domain.OneMonth, average(t, half), 0.05,
		must[domain.Interval](t)(domain.NewInterval(-0.1, 0.2, half)), half, half))
	if got := verdict.On(f, []domain.Quote{made}, made.Day().AddMonths(3)); got.State() != verdict.NoPrice {
		t.Errorf("got %+v, want no price", got)
	}
}

// A split restates every price before it, the one the forecast was made at included.
func TestASplitDoesNotChangeTheVerdict(t *testing.T) {
	half := must[domain.Probability](t)(domain.NewProbability(0.5))
	f := must[domain.Forecast](t)(domain.NewForecast(
		must[domain.Ticker](t)(domain.NewTicker("EXM")), quote(t, "2020-06-30", 100).Day(), quote(t, "2020-06-30", 100), year(t), average(t, half), 0.05,
		must[domain.Interval](t)(domain.NewInterval(-0.1, 0.2, half)), half, half))
	restated := []domain.Quote{quote(t, "2020-06-30", 50), quote(t, "2021-06-30", 55)}
	if growth, _ := verdict.On(f, restated, restated[1].Day()).Growth(); math.Abs(growth-0.1) > 1e-9 {
		t.Errorf("growth = %v, want 0.1", growth)
	}
}

// With a range of 50%, a miss costs four times its size.
func TestMethodsAreScoredBesideThePlainAverage(t *testing.T) {
	half := must[domain.Probability](t)(domain.NewProbability(0.5))
	made := quote(t, "2020-06-30", 100)
	f := must[domain.Forecast](t)(domain.NewForecast(
		must[domain.Ticker](t)(domain.NewTicker("EXM")), made.Day(), made, year(t), average(t, half), 0.05,
		must[domain.Interval](t)(domain.NewInterval(-0.1, 0.2, half)), half, half))
	var tallies verdict.Tallies
	for _, usd := range []float64{109, 125} { // within both ranges, then only within the plain one
		later := quote(t, "2021-06-30", usd)
		tallies.Add(f, verdict.On(f, []domain.Quote{made, later}, later.Day()))
	}
	tallies.Add(f, verdict.Verdict{}) // one that waits does not count
	all := tallies.All()
	if len(all) != 1 || all[0].Judged() != 2 {
		t.Fatalf("got %+v, want one group of two", all)
	}
	own, plain := all[0].Score()
	if math.Abs(own-(0.3+0.3+4*0.05)/2) > 1e-9 || math.Abs(plain-0.5) > 1e-9 {
		t.Errorf("scores %v and %v, want 0.4 and 0.5", own, plain)
	}
	if own, plain := all[0].Inside(); own != 0.5 || plain != 1 {
		t.Errorf("inside %v and %v, want a half and all", own, plain)
	}
	want := map[chance.Event]float64{chance.Gain: 1, chance.BigGain: 0.5, chance.BigLoss: 0} // 10% is not over 10%
	for _, k := range all[0].Chances() {
		if k.Came() != want[k.Event()] || math.Abs(k.Said()-k.Event().In(f)) > 1e-9 {
			t.Errorf("%s: said %v, came %v, want %v and %v", k.Event(), k.Said(), k.Came(), k.Event().In(f), want[k.Event()])
		}
	}
}
