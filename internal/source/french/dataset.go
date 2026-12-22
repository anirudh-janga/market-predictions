// Package french reads the Ken French data library: returns of US portfolios sorted into
// deciles, US and regional factors, and the breakpoints that define the deciles.
//
// The library is copyright Eugene F. Fama and Kenneth R. French. Files are downloaded by
// the user and not redistributed with this program.
package french

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Observations maps the name of a series to its observations.
type Observations map[string][]timeline.Observation

// Dataset is one file of the library and how to read it.
type Dataset struct {
	file  string
	parse func(lines []string) (Observations, error)
}

// Name returns the library's name for the file.
func (d Dataset) Name() string { return d.file }

// Sorts lists the characteristics by which US companies are sorted into deciles.
func Sorts() []string {
	return []string{"value", "profitability", "investment", "momentum", "variance", "beta"}
}

// Regions lists the markets outside the US with factor data.
func Regions() []string { return []string{"europe", "japan", "asia-pacific", "emerging"} }

// DecileSeries names the monthly return of decile d, from 1 (lowest) to 10 (highest).
func DecileSeries(sort string, d int) string { return fmt.Sprintf("us/%s/decile-%d", sort, d) }

// FactorSeries names the monthly return of a factor in a market: "us" or a region. The
// factors are mkt-rf, smb, hml, rmw, cma, wml and rf.
func FactorSeries(market, factor string) string { return market + "/factor/" + factor }

// BreakpointSeries names the value below which the given percentage of NYSE companies fall.
// Percentages run from 5 to 95 in steps of 5.
func BreakpointSeries(sort string, percent int) string {
	return fmt.Sprintf("us/%s/breakpoint-%d", sort, percent)
}

// Datasets lists every file this program uses.
func Datasets() []Dataset {
	sets := []Dataset{
		deciles("Portfolios_Formed_on_BE-ME", "value"),
		deciles("Portfolios_Formed_on_OP", "profitability"),
		deciles("Portfolios_Formed_on_INV", "investment"),
		deciles("10_Portfolios_Prior_12_2", "momentum"),
		deciles("Portfolios_Formed_on_VAR", "variance"),
		deciles("Portfolios_Formed_on_BETA", "beta"),
		factors("F-F_Research_Data_Factors", "us"),
		// The five-factor file repeats the market and size with a later start, so only the
		// two factors it adds are read from it.
		factors("F-F_Research_Data_5_Factors_2x3", "us", "rmw", "cma"),
		factors("F-F_Momentum_Factor", "us"),
		breakpoints("BE-ME_Breakpoints", "value", 2),
		breakpoints("OP_Breakpoints", "profitability", 1),
		breakpoints("INV_Breakpoints", "investment", 1),
		breakpoints("Prior_2-12_Breakpoints", "momentum", 1),
	}
	regional := map[string]string{
		"europe": "Europe", "japan": "Japan", "asia-pacific": "Asia_Pacific_ex_Japan", "emerging": "Emerging",
	}
	for _, region := range Regions() {
		momentum := regional[region] + "_Mom_Factor"
		if region == "emerging" {
			momentum = "Emerging_MOM_Factor"
		}
		sets = append(sets, factors(regional[region]+"_5_Factors", region), factors(momentum, region))
	}
	return sets
}

func deciles(file, sort string) Dataset {
	return Dataset{file, func(lines []string) (Observations, error) { return parseDeciles(lines, sort) }}
}

func factors(file, market string, only ...string) Dataset {
	return Dataset{file, func(lines []string) (Observations, error) { return parseFactors(lines, market, only) }}
}

// breakpoints describes a file whose rows give counts firm counts before the percentiles.
func breakpoints(file, sort string, counts int) Dataset {
	return Dataset{file, func(lines []string) (Observations, error) { return parseBreakpoints(lines, sort, counts) }}
}

// observe records a figure as public when its month ended: returns are visible in the
// market that day, and breakpoints rank companies on prices and accounts already public.
func (o Observations) observe(name string, m domain.Month, value float64) error {
	obs, err := timeline.Observe(m, value, m.End())
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	o[name] = append(o[name], obs)
	return nil
}
