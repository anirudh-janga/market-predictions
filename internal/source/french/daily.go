package french

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// minDays is the least number of days with a return for a month to count, as registered.
const minDays = 15

// month collects the daily log returns of each column.
type month struct {
	of      domain.Month
	returns map[int][]float64
}

// parseDaily reads the first table of a daily file, which must have the given title, and
// gathers its rows by month. A last month that is not over is left out.
func parseDaily(lines []string, value func(cells map[int]float64) map[int]float64) ([]string, []month, error) {
	header := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), ",") })
	if header < 1 {
		return nil, nil, fmt.Errorf("no table header found")
	}
	columns := cells(lines[header])[1:]
	var out []month
	var day time.Time
	for _, line := range lines[header+1:] {
		c := cells(line)
		next, err := time.Parse("20060102", c[0])
		if err != nil {
			break // the first line that is not a day ends the table
		}
		day = next
		if len(c)-1 != len(columns) {
			return nil, nil, fmt.Errorf("%s: %d figures for %d columns", c[0], len(c)-1, len(columns))
		}
		returns, err := parseReturns(c[1:])
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", c[0], err)
		}
		m := domain.MonthOf(day.Year(), day.Month())
		if len(out) == 0 || out[len(out)-1].of != m {
			out = append(out, month{m, map[int][]float64{}})
		}
		for i, r := range value(returns) {
			out[len(out)-1].returns[i] = append(out[len(out)-1].returns[i], math.Log1p(r))
		}
	}
	const longWeekend = 4
	if n := len(out); n > 0 && out[n-1].of.End().DaysSince(domain.DateOf(day)) >= longWeekend {
		out = out[:n-1]
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("the table has no months")
	}
	return columns, out, nil
}

// observeDays sums up the months of one column under the name of an asset.
func (o Observations) observeDays(asset string, column int, months []month) error {
	for _, m := range months {
		returns := m.returns[column]
		if len(returns) < minDays {
			continue
		}
		growth := 0.0
		for _, r := range returns {
			growth += r
		}
		if err := o.observe(series.DailyVariance(asset), m.of, volatility.OfDays(returns)); err != nil {
			return err
		}
		if err := o.observe(series.DailyGrowth(asset), m.of, growth); err != nil {
			return err
		}
	}
	return nil
}

func parseDailyMarket(lines []string) (Observations, error) {
	const excess, bills = 0, 3
	columns, months, err := parseDaily(lines, func(r map[int]float64) map[int]float64 {
		return map[int]float64{excess: r[excess] + r[bills]}
	})
	if err != nil {
		return nil, err
	}
	if len(columns) != 4 || columns[excess] != "Mkt-RF" || columns[bills] != "RF" {
		return nil, fmt.Errorf("unexpected columns %v", columns)
	}
	out := Observations{}
	return out, out.observeDays(series.DailyMarket, excess, months)
}

func parseDailyIndustries(lines []string) (Observations, error) {
	title := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "Returns -- Daily") })
	if title < 0 || !strings.Contains(lines[title], "Value Weight") {
		return nil, fmt.Errorf("expected daily value-weighted returns first")
	}
	columns, months, err := parseDaily(lines, func(r map[int]float64) map[int]float64 { return r })
	if err != nil {
		return nil, err
	}
	out := Observations{}
	for _, asset := range series.DailyAssets() {
		if asset == series.DailyMarket {
			continue
		}
		i := slices.IndexFunc(columns, func(c string) bool { return strings.EqualFold(c, asset) })
		if i < 0 {
			return nil, fmt.Errorf("industry %s is missing", asset)
		}
		if err := out.observeDays(asset, i, months); err != nil {
			return nil, err
		}
	}
	return out, nil
}
