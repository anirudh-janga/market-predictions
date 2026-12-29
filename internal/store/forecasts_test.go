package store_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/store"
)

func forecast(t *testing.T, middle float64) domain.Forecast {
	t.Helper()
	probability := func(p float64) domain.Probability {
		out, err := domain.NewProbability(p)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	ticker, err := domain.NewTicker("EXM")
	if err != nil {
		t.Fatal(err)
	}
	interval, err := domain.NewInterval(-0.2, 0.3, probability(0.8))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := domain.NewInterval(-0.3, 0.4, probability(0.8))
	if err != nil {
		t.Fatal(err)
	}
	var estimates []domain.Estimate
	for i, method := range []string{"chronos-3", "three-windows"} {
		e, err := domain.NewEstimate(method, middle+0.1*float64(i+1))
		if err != nil {
			t.Fatal(err)
		}
		estimates = append(estimates, e)
	}
	basis, err := domain.NewBasis("1", "three-windows", plain, estimates...)
	if err != nil {
		t.Fatal(err)
	}
	q := quote(t, "2026-01-30", 100)
	f, err := domain.NewForecast(ticker, q.Day().AddDays(1), q, domain.OneQuarter, basis, middle, interval, probability(0.6), probability(0.4))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestForecastsAreFinal(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "f.db")
	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	first := forecast(t, 0.05)
	for i, step := range []struct {
		forecast domain.Forecast
		added    int
	}{{first, 1}, {first, 0}, {forecast(t, 0.25), 0}} { // a second opinion the same day does not count
		if n, err := s.SaveForecasts(ctx, []domain.Forecast{step.forecast}); err != nil || n != step.added {
			t.Errorf("step %d: added %d, %v; want %d", i, n, err, step.added)
		}
	}
	got, err := s.Forecasts(ctx)
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], first) {
		t.Errorf("got %+v, %v; want the first forecast", got, err)
	}
	// Even another program that writes to the file cannot alter the record.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, statement := range []string{"UPDATE forecast SET middle = 1", "DELETE FROM forecast", "UPDATE forecast_estimate SET volatility = 1", "DELETE FROM forecast_estimate"} {
		if _, err := db.ExecContext(ctx, statement); err == nil {
			t.Errorf("%s was allowed", statement)
		}
	}
	if _, err := db.ExecContext(ctx, `REPLACE INTO forecast SELECT id, ticker, made, months, version,
		priced, usd, 0.2, low, high, level, gains, beats, method, plain_low, plain_high FROM forecast`); err != nil {
		t.Error(err)
	}
	if got, err := s.Forecasts(ctx); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], first) {
		t.Errorf("after REPLACE: got %+v, %v; want the first forecast", got, err)
	}
}

func TestCompanies(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	ticker := forecast(t, 0).Ticker()
	if _, err := s.Company(ctx, ticker); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an unknown company gave %v", err)
	}
	cik, err := domain.ParseCIK("42")
	if err != nil {
		t.Fatal(err)
	}
	want := domain.NewListing(ticker, cik, "New Name")
	for _, l := range []domain.Listing{domain.NewListing(ticker, cik, "Old Name"), want} {
		if err := s.SaveCompany(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	if all, err := s.Companies(ctx); err != nil || len(all) != 1 || all[0] != want {
		t.Errorf("got %v, %v", all, err)
	}
	if one, err := s.Company(ctx, ticker); err != nil || one != want {
		t.Errorf("got %v, %v", one, err)
	}
}

func TestCalculations(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(ctx, filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	day := domain.MonthOf(2026, time.June).End()
	for _, row := range [][4]string{
		{"chaos", "EXM", "k2", "2"}, {"chaos", "EXM", "k1", "1"}, {"chaos", "EXM", "k2", "3"},
		{"returns", "EXM", "k3", "4"}, {"returns", "OTHER", "k4", "5"},
	} {
		c, err := domain.NewCalculation(row[0], row[1], row[2], day, []byte(row[3]))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveCalculation(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Calculations(ctx, "EXM")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %d results, %v; want the current one of two kinds", len(got), err)
	}
	if string(got[0].Result()) != "2" || string(got[1].Result()) != "4" || got[0].Made() != day {
		t.Errorf("got %s and %s, want 2 and 4: a kept result was replaced", got[0].Result(), got[1].Result())
	}
	if _, err := s.Calculation(ctx, "k9"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("an unknown key gave %v", err)
	}
}

// A file from before horizons were counted in months keeps its forecasts, still final.
func TestForecastsOfYearsSurviveTheUpdate(t *testing.T) {
	ctx, path := context.Background(), filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	old, err := filepath.Glob("migrations/000[1-7]_*.sql")
	if err != nil || len(old) != 7 {
		t.Fatalf("got %v, %v", old, err)
	}
	statements := []string{}
	for _, name := range old {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		statements = append(statements, string(text))
	}
	statements = append(statements, "PRAGMA user_version = 7",
		"INSERT INTO forecast VALUES (4, 'EXM', '2026-01-31', 5, '1', '2026-01-30', 100, 0.1, -0.2, 0.3, 0.8, 0.6, 0.4)")
	for _, s := range statements {
		if _, err := db.ExecContext(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Forecasts(ctx)
	if err != nil || len(got) != 1 || got[0].Horizon().String() != "5 years" || got[0].Return() != 0.1 ||
		got[0].Method() != "past-average" || got[0].Plain() != got[0].Range() {
		t.Errorf("got %+v, %v; want the forecast over five years", got, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if db, err = sql.Open("sqlite", path); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(ctx, "DELETE FROM forecast"); err == nil {
		t.Error("a forecast could be deleted after the update")
	}
}
