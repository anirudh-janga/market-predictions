package french

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
)

const (
	numDeciles     = 10
	percent        = 100
	numPercentiles = 20 // the 5th to the 100th; the 100th is the largest company
)

// row is one month of a table. A missing figure is absent from values.
type row struct {
	month  domain.Month
	values map[int]float64 // by column
}

// table is the first table of a library file, which always holds monthly returns.
// Later tables hold annual returns, firm counts and equal-weighted returns.
type table struct {
	title   string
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
	t := table{title: strings.TrimSpace(lines[header-1]), columns: cells(lines[header])[1:]}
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

func parseDeciles(lines []string, p premium.Premium) (Observations, error) {
	t, err := parseTable(lines)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(t.title, "Value Weight") || !strings.Contains(t.title, "Monthly") {
		return nil, fmt.Errorf("expected monthly value-weighted returns, found %q", t.title)
	}
	first := len(t.columns) - numDeciles // coarser sorts, when present, come before the deciles
	if first < 0 || !strings.HasPrefix(t.columns[first], "Lo") ||
		!strings.HasPrefix(t.columns[len(t.columns)-1], "Hi") {
		return nil, fmt.Errorf("the last ten columns are not deciles: %v", t.columns)
	}
	out := Observations{}
	for _, r := range t.rows {
		for i, x := range r.values {
			if i < first {
				continue
			}
			if err := out.observe(series.Decile(p, i-first+1), r.month, x); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func parseFactors(lines []string, market string, only []string) (Observations, error) {
	t, err := parseTable(lines)
	if err != nil {
		return nil, err
	}
	out := Observations{}
	for _, r := range t.rows {
		for i, x := range r.values {
			factor := factorName(t.columns[i])
			if len(only) > 0 && !slices.Contains(only, factor) {
				continue
			}
			if err := out.observe(series.Factor(market, factor), r.month, x); err != nil {
				return nil, err
			}
		}
	}
	for _, factor := range only {
		if len(out[series.Factor(market, factor)]) == 0 {
			return nil, fmt.Errorf("factor %s is missing", factor)
		}
	}
	return out, nil
}

// factorName hides that the library calls momentum "Mom" in the US and "WML" elsewhere.
func factorName(column string) string {
	name := strings.ToLower(column)
	if name == "mom" {
		return "wml"
	}
	return name
}

// parseBreakpoints reads rows of a date, firm counts, and the 5th to 100th percentiles.
// Yearly rows describe the sort made at the end of June.
func parseBreakpoints(lines []string, p premium.Premium, counts int) (Observations, error) {
	out := Observations{}
	for _, line := range lines {
		c := cells(strings.TrimRight(line, ", \r"))
		m, ok := breakpointMonth(c[0])
		if !ok {
			continue
		}
		// An exact count matters: one column too many would silently shift every percentile.
		first := 1 + counts
		if len(c) != first+numPercentiles {
			return nil, fmt.Errorf("%s: %d columns, expected %d", m, len(c), first+numPercentiles)
		}
		for i, s := range c[first : first+numPercentiles-1] {
			x, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("%s: breakpoint %q: %w", m, s, err)
			}
			if err := out.observe(series.Breakpoint(p, 5*(i+1)), m, x); err != nil {
				return nil, err
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no breakpoints found")
	}
	return out, nil
}

func breakpointMonth(s string) (domain.Month, bool) {
	if len(s) == 4 {
		s += fmt.Sprintf("%02d", int(time.June))
	}
	m, err := domain.ParseMonth(s)
	return m, err == nil
}

func cells(line string) []string {
	out := strings.Split(line, ",")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}
