package volatility_test

import (
	"math"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// settled is a forecast after which the price moved by 20% a year. The methods a and b were off
// by these factors.
func settled(t *testing.T, ticker string, month int, a, b float64) volatility.Settled {
	t.Helper()
	name, err := domain.NewTicker(ticker)
	if err != nil {
		t.Fatal(err)
	}
	out := volatility.Settled{Ticker: name, Made: domain.MonthOf(2027, time.January).Add(month), Actual: 0.2}
	for method, factor := range map[string]float64{"a": a, "b": b} {
		if factor == 0 {
			continue // it had no estimate
		}
		e, err := domain.NewEstimate(method, 0.2*factor)
		if err != nil {
			t.Fatal(err)
		}
		out.Estimates = append(out.Estimates, e)
	}
	return out
}

func TestWeightsFollowTheRecord(t *testing.T) {
	const once, twice = 1.2, 1.44 // the second is off by twice as much in logs, so by four times when squared
	months := func(n int, a, b float64) (out []volatility.Settled) {
		for i := range n {
			out = append(out, settled(t, "EXM", i, a, b))
		}
		return out
	}
	start := []volatility.Share{{Method: "a", Weight: 0.6}, {Method: "b", Weight: 0.4}}
	for name, c := range map[string]struct {
		record  []volatility.Settled
		horizon domain.Horizon
		b       float64 // weight before the division
	}{
		"nothing settled":           {nil, domain.OneMonth, 0.4},
		"equally good":              {months(12, once, once), domain.OneMonth, 0.4},
		"a year of worse":           {months(12, once, twice), domain.OneMonth, 0.4 * 36 / (24 + 12*4)},
		"a year of better":          {months(12, twice, once), domain.OneMonth, 0.4 * 36 / (24 + 12*0.25)},
		"quarters overlap":          {months(12, once, twice), domain.OneQuarter, 0.4 * 28 / (24 + 4*4)},
		"only common ones count":    {append(months(12, once, twice), settled(t, "EXM", 20, once, 0)), domain.OneMonth, 0.4 * 36 / (24 + 12*4)},
		"a day more is no evidence": {append(months(12, once, twice), months(12, once, twice)...), domain.OneMonth, 0.4 * 36 / (24 + 12*4)},
	} {
		got := volatility.Learn(start, c.record, c.horizon)
		if want := c.b / (0.6 + c.b); math.Abs(got[1].Weight-want) > 1e-9 || math.Abs(got[0].Weight+got[1].Weight-1) > 1e-12 {
			t.Errorf("%s: got %v, want %v for b", name, got, want)
		}
	}
	if start[1].Weight != 0.4 {
		t.Error("learning changed the starting weights")
	}
}

func TestACompanyCountsOnceInAMonth(t *testing.T) {
	record := []volatility.Settled{
		settled(t, "AAA", 0, 1.2, 1.2), settled(t, "AAA", 0, 1.2, 1.2), settled(t, "AAA", 0, 1.2, 1.2), settled(t, "BBB", 0, 1.2, 1.44),
	}
	start := []volatility.Share{{Method: "a", Weight: 0.5}, {Method: "b", Weight: 0.5}}
	want := 0.5 * 25 / (24 + 2.5) // the ratio is the mean of 1 and 4
	if got := volatility.Learn(start, record, domain.OneMonth); math.Abs(got[1].Weight-want/(0.5+want)) > 1e-9 {
		t.Errorf("got %v", got)
	}
}
