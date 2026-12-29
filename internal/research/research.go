// Package research lists the files behind the studies, for every command that downloads them.
package research

import (
	"context"
	"net/http"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/cboe"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/options"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Datasets returns the files, to be read with the given client from the given address.
func Datasets(h *http.Client, frenchURL string) []app.Dataset {
	return datasets(french.NewClient(h, frenchURL), french.Datasets())
}

// DailyDatasets returns the large files of daily returns, which only the studies need.
func DailyDatasets(h *http.Client, frenchURL string) []app.Dataset {
	return datasets(french.NewClient(h, frenchURL), french.DailyDatasets())
}

// OptionsDatasets returns what options implied for the US market and for Apple up to a day,
// which only the test of options needs.
func OptionsDatasets(h *http.Client, cboeURL, optionsURL string, today domain.Date) []app.Dataset {
	return []app.Dataset{
		app.NewDataset("VIX", func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
			implied, err := cboe.VIX(ctx, h, cboeURL)
			return map[timeline.Name][]timeline.Observation{series.ImpliedVolatility(series.DailyMarket): implied}, err
		}),
		app.NewDataset("Options on Apple", func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
			past, err := options.NewClient(h, optionsURL).Apple(ctx, today.LastFullMonth())
			return map[timeline.Name][]timeline.Observation{
				series.ImpliedVolatility(series.Apple): past.Implied,
				series.DailyVariance(series.Apple):     past.Variance,
			}, err
		}),
	}
}

func datasets(library *french.Client, files []french.Dataset) []app.Dataset {
	var out []app.Dataset
	for _, d := range files {
		out = append(out, app.NewDataset(d.Name(), func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
			return library.Fetch(ctx, d)
		}))
	}
	return out
}
