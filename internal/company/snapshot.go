// Package company judges one listed company as of a day: how it ranks on the premiums that
// were studied, what simple models say it is worth, and the range of outcomes to expect.
package company

import (
	"fmt"
	"sort"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// How old figures may be before they no longer describe the company.
const (
	maxPriceDays     = 31
	maxAccountMonths = 18
	// Counts come every quarter, some months late. A short limit matters: prices are restated
	// for a split at once, and the count only when it is next filed.
	maxShareMonths = 7
)

// maxBookToMarket is far above any real company's ratio. A higher one means that the share
// count is of another class than the price, as with Berkshire Hathaway's two classes.
const maxBookToMarket = 20

// Snapshot is what was publicly known about a company on a day.
type Snapshot struct {
	day     domain.Date
	quotes  []domain.Quote // oldest first, none after day
	reader  timeline.Reader
	cik     domain.CIK
	year    domain.Month // the month in which the last reported business year ended
	equity  float64
	shares  float64
	monthly map[domain.Month]float64 // last price of each month that has ended
}

// Look gathers what was known on a day. It fails if the price, the accounts or the share
// count are missing or too old to say anything about that day.
func Look(library timeline.Library, cik domain.CIK, quotes []domain.Quote, day domain.Date) (Snapshot, error) {
	n := sort.Search(len(quotes), func(i int) bool { return quotes[i].Day().After(day) })
	s := Snapshot{day: day, quotes: quotes[:n:n], reader: library.AsOf(day), cik: cik}
	if n == 0 || day.DaysSince(quotes[n-1].Day()) > maxPriceDays {
		return Snapshot{}, fmt.Errorf("there is no price from the %d days before %s", maxPriceDays, day)
	}
	var err error
	if s.year, s.equity, err = s.recent(series.Equity, maxAccountMonths); err != nil {
		return Snapshot{}, err
	}
	if _, s.shares, err = s.recent(series.Shares, maxShareMonths); err != nil {
		return Snapshot{}, err
	}
	if s.equity/s.MarketValue() > maxBookToMarket {
		return Snapshot{}, fmt.Errorf("the reported share count (%.0f) does not fit the share price (%s)", s.shares, s.Price())
	}
	s.monthly = MonthEnds(s.quotes, day)
	return s, nil
}

// SharedSeries names the series that every snapshot reads beside the company's own.
func SharedSeries() []timeline.Name {
	names := []timeline.Name{series.MarketExcess, series.Bills}
	for _, c := range characteristics() {
		for percent := 10; percent <= 90; percent += 10 {
			names = append(names, series.Breakpoint(c.premium, percent))
		}
	}
	return names
}

func (s Snapshot) recent(i series.Item, maxMonths int) (domain.Month, float64, error) {
	m, x, ok := s.reader.Latest(series.Account(s.cik, i))
	if !ok {
		return m, 0, fmt.Errorf("the company has not reported its %s", i)
	}
	if s.day.Month().Sub(m) > maxMonths {
		return m, 0, fmt.Errorf("the last reported %s is from %s, too old to use", i, m)
	}
	return m, x, nil
}

// MonthEnds returns the last price in each month that ended by day.
func MonthEnds(quotes []domain.Quote, day domain.Date) map[domain.Month]float64 {
	out := map[domain.Month]float64{}
	for _, q := range quotes {
		if m := q.Day().Month(); !m.End().After(day) {
			out[m] = q.Price().USD()
		}
	}
	return out
}

// Day returns the day of the snapshot.
func (s Snapshot) Day() domain.Date { return s.day }

// Quote returns the last price and its day.
func (s Snapshot) Quote() domain.Quote { return s.quotes[len(s.quotes)-1] }

// Price returns the last price.
func (s Snapshot) Price() domain.Price { return s.Quote().Price() }

// MarketValue returns the price of all shares together, in dollars.
func (s Snapshot) MarketValue() float64 { return s.Price().USD() * s.shares }

// YearEnd returns the month in which the last reported business year ended.
func (s Snapshot) YearEnd() domain.Month { return s.year }

// annual returns an item of the business year that ended yearsAgo years before the last.
func (s Snapshot) annual(i series.Item, yearsAgo int) (float64, bool) {
	return annualAt(s.reader, s.cik, i, s.year.Add(-12*yearsAgo))
}

// annualAt allows a year to end a month early or late: many companies end theirs on a
// weekday near the end of a month.
func annualAt(r timeline.Reader, cik domain.CIK, i series.Item, year domain.Month) (float64, bool) {
	for _, shift := range []int{0, -1, 1} {
		if x, ok := r.At(series.Account(cik, i), year.Add(shift)); ok {
			return x, true
		}
	}
	return 0, false
}
