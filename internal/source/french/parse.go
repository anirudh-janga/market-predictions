package french

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

const percent = 100

// row is one month of a table. A missing figure is absent from values.
type row struct {
	month  domain.Month
	values map[int]float64 // by column
}

// table is the first table of a library file, which always holds monthly returns.
// Later tables hold annual returns, firm counts and equal-weighted returns.
type table struct {
	columns []string
	rows    []row
}

func parseTable(lines []string) (table, error) {
	header := slices.IndexFunc(lines, func(l string) bool {
		return strings.HasPrefix(strings.TrimSpace(l), ",")
	})
	if header < 1 {
		return table{}, fmt.Errorf("no table header found")
	}
	t := table{columns: cells(lines[header])[1:]}
	for _, line := range lines[header+1:] {
		c := cells(line)
		m, err := domain.ParseMonth(c[0])
		if err != nil {
			break // the first line that is not a month ends the table
		}
		if len(c)-1 != len(t.columns) {
			return table{}, fmt.Errorf("%s: %d figures for %d columns", m, len(c)-1, len(t.columns))
		}
		values, err := parseReturns(c[1:])
		if err != nil {
			return table{}, fmt.Errorf("%s: %w", m, err)
		}
		t.rows = append(t.rows, row{m, values})
	}
	if len(t.rows) == 0 {
		return table{}, fmt.Errorf("the table has no months")
	}
	return t, nil
}

// parseReturns converts percentages to fractions and drops the library's codes for a
// missing figure. No real return can be below -100%.
func parseReturns(cells []string) (map[int]float64, error) {
	out := make(map[int]float64, len(cells))
	for i, c := range cells {
		x, err := strconv.ParseFloat(c, 64)
		if err != nil {
			return nil, fmt.Errorf("figure %q: %w", c, err)
		}
		if x == -99.99 || x == -999 {
			continue
		}
		if x <= -percent {
			return nil, fmt.Errorf("return of %v%% is impossible", x)
		}
		out[i] = x / percent
	}
	return out, nil
}

func parseFactors(lines []string) (Observations, error) {
	t, err := parseTable(lines)
	if err != nil {
		return nil, err
	}
	out := Observations{}
	for _, r := range t.rows {
		for i, x := range r.values {
			if err := out.observe(series.Factor(strings.ToLower(t.columns[i])), r.month, x); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range []timeline.Name{series.MarketExcess, series.Bills} {
		if len(out[name]) == 0 {
			return nil, fmt.Errorf("%s is missing", name)
		}
	}
	return out, nil
}

func cells(line string) []string {
	out := strings.Split(line, ",")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}
