// Package research lists the files behind the studies, for every command that downloads them.
package research

import (
	"context"
	"net/http"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Datasets returns the files, to be read with the given client from the given addresses.
func Datasets(h *http.Client, frenchURL, shillerURL string) []app.Dataset {
	library := french.NewClient(h, frenchURL)
	out := []app.Dataset{app.NewDataset("Shiller", func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
		return shiller.Fetch(ctx, h, shillerURL)
	})}
	for _, d := range french.Datasets() {
		out = append(out, app.NewDataset(d.Name(), func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
			return library.Fetch(ctx, d)
		}))
	}
	return out
}
