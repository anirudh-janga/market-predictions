package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

func TestNewTicker(t *testing.T) {
	tests := []struct{ in, want string }{ // an empty want means an error
		{"aapl", "AAPL"}, {" msft ", "MSFT"}, {"BRK.B", "BRK-B"}, {"brk-b", "BRK-B"},
		{"", ""}, {"1ABC", ""}, {"TOOLONGNAME", ""}, {"A;DROP", ""}, {"../etc", ""},
	}
	for _, tt := range tests {
		got, err := domain.NewTicker(tt.in)
		if (err != nil) != (tt.want == "") || got.String() != tt.want {
			t.Errorf("NewTicker(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
}

func TestParseCIK(t *testing.T) {
	for _, in := range []string{"320193", "0000320193", "CIK0000320193"} {
		if got, err := domain.ParseCIK(in); err != nil || got.String() != "0000320193" {
			t.Errorf("ParseCIK(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "0", "-5", "+5", "12345678901", "abc"} {
		if _, err := domain.ParseCIK(in); err == nil {
			t.Errorf("ParseCIK(%q) succeeded", in)
		}
	}
}

func TestInvalidNumbersAreRejected(t *testing.T) {
	for _, x := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, err := domain.NewPrice(x); err == nil {
			t.Errorf("NewPrice(%v) succeeded", x)
		}
	}
	for _, x := range []float64{-0.01, 1.01, math.NaN()} {
		if _, err := domain.NewProbability(x); err == nil {
			t.Errorf("NewProbability(%v) succeeded", x)
		}
	}
	for _, x := range [][2]float64{{2, 1}, {math.NaN(), 1}, {0, math.Inf(1)}} {
		if _, err := domain.NewInterval(x[0], x[1], domain.Probability{}); err == nil {
			t.Errorf("NewInterval(%v) succeeded", x)
		}
	}
}

func TestDates(t *testing.T) {
	if _, err := domain.NewDate(2023, time.February, 29); err == nil {
		t.Error("29 February 2023 was accepted")
	}
	d, err := domain.ParseDate("2024-02-10")
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Month().End().String(); got != "2024-02-29" {
		t.Errorf("end of month = %s", got)
	}
	if got := d.Month().Add(-2); got.String() != "2023-12" || d.Month().Sub(got) != 2 {
		t.Errorf("two months earlier = %s", got)
	}
	if got := d.AddDays(20).DaysSince(d); got != 20 {
		t.Errorf("days between = %d", got)
	}
	var first domain.Date
	if got := first.AddDays(d.DaysSince(first)); got != d {
		t.Errorf("a gap of two thousand years came back as %s", got)
	}
}

func TestParseMonth(t *testing.T) {
	if m, err := domain.ParseMonth("192607"); err != nil || m.String() != "1926-07" {
		t.Errorf("got %v, %v", m, err)
	}
	for _, in := range []string{"1926", "192613", "19260701", "abc"} {
		if _, err := domain.ParseMonth(in); err == nil {
			t.Errorf("ParseMonth(%q) succeeded", in)
		}
	}
}

func TestParseHorizon(t *testing.T) {
	if h, err := domain.ParseHorizon(3); err != nil || h != domain.OneQuarter || h.String() != "3 months" {
		t.Errorf("got %v, %v", h, err)
	}
	if h, err := domain.ParseHorizon(60); err != nil || h.String() != "5 years" {
		t.Errorf("a forecast kept from before cannot be read: %v, %v", h, err)
	}
	if _, err := domain.ParseHorizon(2); err == nil {
		t.Error("two months was accepted")
	}
}

func TestTotalReturnOverAHorizon(t *testing.T) {
	if got := domain.OneQuarter.Total(math.Pow(1.1, 4) - 1); math.Abs(got-0.1) > 1e-12 {
		t.Errorf("four quarters of 10%% gave %v for one", got)
	}
}

func TestAddMonthsKeepsToTheMonth(t *testing.T) {
	for _, c := range []struct {
		from   string
		months int
		want   string
	}{{"2024-02-29", 12, "2025-02-28"}, {"2026-01-31", 1, "2026-02-28"}, {"2026-01-15", 36, "2029-01-15"}} {
		d, err := domain.ParseDate(c.from)
		if err != nil {
			t.Fatal(err)
		}
		if got := d.AddMonths(c.months).String(); got != c.want {
			t.Errorf("%s plus %d months is %s, want %s", c.from, c.months, got, c.want)
		}
	}
}
