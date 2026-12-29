// Package french reads the Ken French data library: returns of US portfolios sorted into
// deciles, the US market, and the breakpoints that define the deciles.
//
// The library is copyright Eugene F. Fama and Kenneth R. French. Files are downloaded by
// the user and not redistributed with this program.
package french

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Observations maps the name of a series to its observations.
type Observations map[timeline.Name][]timeline.Observation

// Dataset is one file of the library and how to read it.
type Dataset struct {
	file  string
	parse func(lines []string) (Observations, error)
}

// Name returns the library's name for the file.
func (d Dataset) Name() string { return d.file }

// Datasets lists every file this program uses.
func Datasets() []Dataset {
	return []Dataset{
		deciles("Portfolios_Formed_on_BE-ME", premium.Value),
		deciles("Portfolios_Formed_on_OP", premium.Profitability),
		deciles("Portfolios_Formed_on_INV", premium.Investment),
		deciles("10_Portfolios_Prior_12_2", premium.Momentum),
		deciles("Portfolios_Formed_on_VAR", premium.Variance),
		deciles("Portfolios_Formed_on_BETA", premium.Beta),
		{"F-F_Research_Data_Factors", parseFactors},
		breakpoints("BE-ME_Breakpoints", premium.Value, 2),
		breakpoints("OP_Breakpoints", premium.Profitability, 1),
		breakpoints("INV_Breakpoints", premium.Investment, 1),
		breakpoints("Prior_2-12_Breakpoints", premium.Momentum, 1),
	}
}

// DailyDatasets lists the files of daily returns. Only the studies need them.
func DailyDatasets() []Dataset {
	return []Dataset{
		{"F-F_Research_Data_Factors_daily", parseDailyMarket},
		{"49_Industry_Portfolios_daily", parseDailyIndustries},
	}
}

func deciles(file string, p premium.Premium) Dataset {
	return Dataset{file, func(lines []string) (Observations, error) { return parseDeciles(lines, p) }}
}

// breakpoints describes a file whose rows give counts firm counts before the percentiles.
func breakpoints(file string, p premium.Premium, counts int) Dataset {
	return Dataset{file, func(lines []string) (Observations, error) { return parseBreakpoints(lines, p, counts) }}
}

// observe records a figure as public when its month ended: returns are visible in the
// market that day, and breakpoints rank companies on prices and accounts already public.
func (o Observations) observe(name timeline.Name, m domain.Month, value float64) error {
	obs, err := timeline.Observe(m, value, m.End())
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	o[name] = append(o[name], obs)
	return nil
}
