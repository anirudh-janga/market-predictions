package company_test

import (
	"math"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// world is the data about one invented company, open to change by each test.
type world struct {
	accounts map[series.Item]map[domain.Month]float64
	prices   func(domain.Month) float64
	day      domain.Date
	market   map[timeline.Name]map[domain.Month]float64
	daily    []domain.Quote // instead of the month-end prices, if given
}

var lastYear = domain.MonthOf(2025, time.December)

func ordinary() world {
	year := func(now, before float64) map[domain.Month]float64 {
		return map[domain.Month]float64{lastYear: now, lastYear.Add(-12): before}
	}
	return world{
		accounts: map[series.Item]map[domain.Month]float64{
			series.Equity: year(500, 480), series.NetIncome: year(60, 55), series.Shares: {lastYear.Add(3): 10},
		},
		prices: func(m domain.Month) float64 { return 100 + float64(m.Sub(lastYear)) },
		day:    domain.MonthOf(2026, time.June).End(),
	}
}

func monthly(t *testing.T, name timeline.Name, values map[domain.Month]float64, lag int) timeline.Series {
	t.Helper()
	var obs []timeline.Observation
	for m, x := range values {
		o, err := timeline.Observe(m, x, m.Add(lag).End())
		if err != nil {
			t.Fatal(err)
		}
		obs = append(obs, o)
	}
	s, err := timeline.NewSeries(name, obs)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func cik(t *testing.T) domain.CIK {
	t.Helper()
	c, err := domain.ParseCIK("42")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// look builds the snapshot. Accounts are public two months after the year ends.
func (w world) look(t *testing.T) (company.Snapshot, error) {
	t.Helper()
	var all []timeline.Series
	for item, values := range w.accounts {
		if len(values) > 0 {
			all = append(all, monthly(t, series.Account(cik(t), item), values, 2))
		}
	}
	for name, values := range w.market {
		all = append(all, monthly(t, name, values, 0))
	}
	library, err := timeline.NewLibrary(all...)
	if err != nil {
		t.Fatal(err)
	}
	var quotes []domain.Quote
	for m := lastYear.Add(-83); !m.End().After(w.day.AddDays(40)); m = m.Add(1) {
		p, err := domain.NewPrice(w.prices(m))
		if err != nil {
			t.Fatal(err)
		}
		quotes = append(quotes, domain.NewQuote(m.End(), p))
	}
	if w.daily != nil {
		quotes = w.daily
	}
	return company.Look(library, cik(t), quotes, w.day)
}

func (w world) mustLook(t *testing.T) company.Snapshot {
	t.Helper()
	s, err := w.look(t)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if !(math.Abs(got-want) <= 1e-9*max(1, math.Abs(want))) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestLaterPricesAreNotSeen(t *testing.T) {
	near(t, "price", ordinary().mustLook(t).Price().USD(), 106)
}

func TestUnusableCompaniesAreRefused(t *testing.T) {
	for name, spoil := range map[string]func(*world){
		"no accounts":            func(w *world) { delete(w.accounts, series.Equity) },
		"old share count":        func(w *world) { w.accounts[series.Shares] = map[domain.Month]float64{lastYear.Add(-3): 10} },
		"another class of share": func(w *world) { w.accounts[series.Shares][lastYear.Add(3)] = 0.01 },
		"accounts not yet filed": func(w *world) { w.accounts[series.Equity] = map[domain.Month]float64{w.day.Month(): 500} },
		"before any price":       func(w *world) { w.day = domain.MonthOf(2000, time.January).End() },
	} {
		w := ordinary()
		spoil(&w)
		if _, err := w.look(t); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
