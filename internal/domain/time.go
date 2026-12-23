package domain

import (
	"fmt"
	"time"
)

// Date is a calendar day with no time zone. The zero Date is 1 January, year 1.
type Date struct{ t time.Time }

// NewDate returns the given day, or an error if the calendar has no such day.
func NewDate(year int, month time.Month, day int) (Date, error) {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || t.Month() != month || t.Day() != day {
		return Date{}, fmt.Errorf("no such day: %d-%d-%d", year, month, day)
	}
	return Date{t}, nil
}

// ParseDate reads a day written as YYYY-MM-DD.
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Date{}, fmt.Errorf("date %q is not YYYY-MM-DD", s)
	}
	return Date{t}, nil
}

// DateOf returns the UTC day on which t falls.
func DateOf(t time.Time) Date {
	y, m, d := t.UTC().Date()
	return Date{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

// AddDays returns the day n days later, or earlier when n is negative.
func (d Date) AddDays(n int) Date { return Date{d.t.AddDate(0, 0, n)} }

// LastFullMonth returns the latest month that has ended by the close of the day.
func (d Date) LastFullMonth() Month {
	if m := d.Month(); m.End().After(d) {
		return m.Add(-1)
	}
	return d.Month()
}

// AddMonths returns the same day n months later, or the last day of that month if it is
// shorter.
func (d Date) AddMonths(n int) Date {
	last := d.Month().Add(n).End()
	return last.AddDays(min(d.t.Day()-last.t.Day(), 0))
}

// DaysSince returns the number of days from e to d. It avoids time.Duration, which cannot
// hold more than about 292 years.
func (d Date) DaysSince(e Date) int { return int((d.t.Unix() - e.t.Unix()) / 86_400) }

// Compare returns -1, 0 or +1 as d is before, equal to or after e.
func (d Date) Compare(e Date) int { return d.t.Compare(e.t) }

// After reports whether d is later than e.
func (d Date) After(e Date) bool { return d.t.After(e.t) }

// Before reports whether d is earlier than e.
func (d Date) Before(e Date) bool { return d.t.Before(e.t) }

// Month returns the month containing d.
func (d Date) Month() Month { return MonthOf(d.t.Year(), d.t.Month()) }

// String formats d as YYYY-MM-DD.
func (d Date) String() string { return d.t.Format(time.DateOnly) }

// Month is a calendar month. The zero Month is January of year 0.
type Month struct{ n int }

// MonthOf returns a month. Out-of-range months carry into the year, as in package time.
func MonthOf(year int, month time.Month) Month { return Month{year*12 + int(month) - 1} }

// ParseMonth reads a month written as YYYYMM, the form used by the Ken French library.
func ParseMonth(s string) (Month, error) {
	t, err := time.Parse("200601", s)
	if err != nil {
		return Month{}, fmt.Errorf("month %q is not YYYYMM", s)
	}
	return MonthOf(t.Year(), t.Month()), nil
}

// Add returns the month n months later, or earlier when n is negative.
func (m Month) Add(n int) Month { return Month{m.n + n} }

// Sub returns the number of months from o to m.
func (m Month) Sub(o Month) int { return m.n - o.n }

// Year returns the calendar year.
func (m Month) Year() int { return m.n / 12 }

// Calendar returns the month within the year.
func (m Month) Calendar() time.Month { return time.Month(m.n%12 + 1) }

// End returns the last day of the month.
func (m Month) End() Date {
	return Date{time.Date(m.Year(), m.Calendar()+1, 0, 0, 0, 0, 0, time.UTC)}
}

// String formats m as YYYY-MM.
func (m Month) String() string { return fmt.Sprintf("%04d-%02d", m.Year(), int(m.Calendar())) }

// Horizon is how far ahead a forecast looks. Only the long horizons this app studies
// exist; the zero Horizon is one year.
type Horizon struct{ extra int }

// The supported horizons.
var (
	OneYear    = Horizon{}
	ThreeYears = Horizon{extra: 2}
	FiveYears  = Horizon{extra: 4}
)

// Horizons lists every supported horizon, shortest first.
func Horizons() []Horizon { return []Horizon{OneYear, ThreeYears, FiveYears} }

// ParseHorizon returns the horizon of the given number of years.
func ParseHorizon(years int) (Horizon, error) {
	for _, h := range Horizons() {
		if h.Years() == years {
			return h, nil
		}
	}
	return Horizon{}, fmt.Errorf("horizon must be 1, 3 or 5 years, not %d", years)
}

// Years returns the length in years.
func (h Horizon) Years() int { return h.extra + 1 }

// Months returns the length in months.
func (h Horizon) Months() int { return h.Years() * 12 }

// String formats h as, for example, "3y".
func (h Horizon) String() string { return fmt.Sprintf("%dy", h.Years()) }
