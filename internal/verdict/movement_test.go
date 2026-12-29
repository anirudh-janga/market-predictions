package verdict_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/verdict"
)

// A price that moves by 1% a day has a yearly volatility of 1% times the root of 252.
func TestSettleMeasuresTheMovementThatFollowed(t *testing.T) {
	level := must[domain.Probability](t)(domain.NewProbability(0.8))
	plain := must[domain.Interval](t)(domain.NewInterval(-0.2, 0.3, level))
	made := quote(t, "2026-01-30", 100)
	forecastBy := func(estimates ...domain.Estimate) domain.Forecast {
		basis := must[domain.Basis](t)(domain.NewBasis("4", "blend", plain, estimates...))
		return must[domain.Forecast](t)(domain.NewForecast(must[domain.Ticker](t)(domain.NewTicker("EXM")),
			made.Day(), made, domain.OneMonth, basis, 0.05, plain, level, level))
	}
	said := must[domain.Estimate](t)(domain.NewEstimate("three-windows", 0.2))
	prices := func(every int) (out []domain.Quote) {
		for i := -20; i <= 40; i += every {
			size := 0.05 // before and after the month, which must not count
			if i > 0 && i <= made.Day().AddMonths(1).DaysSince(made.Day()) {
				size = 0.01
			}
			last := 0.0
			if n := len(out); n > 0 {
				last = math.Log(out[n-1].Price().USD() / 100)
			}
			if len(out)%2 == 0 {
				size = -size
			}
			out = append(out, domain.NewQuote(made.Day().AddDays(i), must[domain.Price](t)(domain.NewPrice(100*math.Exp(last+size)))))
		}
		return out
	}
	due := made.Day().AddMonths(1)
	for name, c := range map[string]struct {
		forecast domain.Forecast
		every    int
		today    domain.Date
		settled  bool
	}{
		"judged":         {forecastBy(said), 1, due.AddDays(5), true},
		"not due":        {forecastBy(said), 1, due.AddDays(-1), false},
		"no estimates":   {forecastBy(), 1, due.AddDays(5), false},
		"too few prices": {forecastBy(said), 4, due.AddDays(5), false},
	} {
		got, ok := verdict.Settle(c.forecast, prices(c.every), c.today)
		if ok != c.settled {
			t.Errorf("%s: settled %v", name, ok)
		}
		if want := 0.01 * math.Sqrt(252); ok && math.Abs(got.Actual-want) > 1e-9 {
			t.Errorf("%s: moved by %v, want %v", name, got.Actual, want)
		}
	}
}
