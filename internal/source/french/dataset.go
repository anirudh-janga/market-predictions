// Package french reads the Ken French data library: returns of the US market and of its
// industries.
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
type Observations map[timeline.Name][]timeline.Observation

// Dataset is one file of the library and how to read it.
type Dataset struct {
	file  string
	parse func(lines []string) (Observations, error)
}

// Name returns the library's name for the file.
func (d Dataset) Name() string { return d.file }

// Datasets lists the files of monthly returns, which every forecast needs.
func Datasets() []Dataset {
	return []Dataset{
		{"F-F_Research_Data_Factors", parseFactors},
	}
}

// DailyDatasets lists the files of daily returns. Only the studies need them.
func DailyDatasets() []Dataset {
	return []Dataset{
		{"F-F_Research_Data_Factors_daily", parseDailyMarket},
		{"49_Industry_Portfolios_daily", parseDailyIndustries},
	}
}

// observe records a figure as public when its month ended: returns are visible in the
// market that day.
func (o Observations) observe(name timeline.Name, m domain.Month, value float64) error {
	obs, err := timeline.Observe(m, value, m.End())
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	o[name] = append(o[name], obs)
	return nil
}
