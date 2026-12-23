// Package app holds the use cases. The terminal, command-line and agent front ends all
// call this service and add nothing but presentation.
package app

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"golang.org/x/sync/errgroup"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// SeriesStore keeps series of monthly figures.
type SeriesStore interface {
	SaveObservations(ctx context.Context, name string, obs []timeline.Observation, retrieved domain.Date) (int, error)
	Series(ctx context.Context, name string) (timeline.Series, error)
}

// Dataset is a file of series that can be downloaded.
type Dataset struct {
	name  string
	fetch func(context.Context) (map[string][]timeline.Observation, error)
}

// ResearchData lists the files behind the studies, read with the given client from the
// given addresses.
func ResearchData(h *http.Client, frenchURL, shillerURL string) []Dataset {
	client := french.NewClient(h, frenchURL)
	out := []Dataset{{"Shiller", func(ctx context.Context) (map[string][]timeline.Observation, error) {
		return shiller.Fetch(ctx, h, shillerURL)
	}}}
	for _, d := range french.Datasets() {
		out = append(out, Dataset{d.Name(), func(ctx context.Context) (map[string][]timeline.Observation, error) {
			return client.Fetch(ctx, d)
		}})
	}
	return out
}

// Refreshed says what a refresh of one dataset did.
type Refreshed struct {
	Dataset string `json:"dataset"`
	Added   int    `json:"added"`            // figures that are new or were revised
	Error   string `json:"error,omitempty"`  // why it could not be refreshed
	Ticker  string `json:"ticker,omitempty"` // the company it is about, if any
}

// parallelDownloads is kept low out of courtesy to the publishers.
const parallelDownloads = 4

// RefreshSeries downloads the datasets and stores what changed. It can be repeated at any
// time. One publisher being down does not stop the others: the result names each failure,
// and an error is returned only when nothing could be refreshed.
func RefreshSeries(ctx context.Context, s SeriesStore, today domain.Date, datasets []Dataset) ([]Refreshed, error) {
	out := refreshAll(ctx, s, today, datasets)
	return out, allFailed(out)
}

func refreshAll(ctx context.Context, s SeriesStore, today domain.Date, datasets []Dataset) []Refreshed {
	out := make([]Refreshed, len(datasets))
	var group errgroup.Group
	group.SetLimit(parallelDownloads)
	for i, d := range datasets {
		group.Go(func() error {
			added, err := d.refresh(ctx, s, today)
			out[i] = Refreshed{Dataset: d.name, Added: added}
			if err != nil {
				out[i].Error = err.Error()
			}
			return nil
		})
	}
	_ = group.Wait() // failures are in the results
	return out
}

func allFailed(results []Refreshed) error {
	worked := func(r Refreshed) bool { return r.Error == "" }
	if len(results) == 0 || slices.ContainsFunc(results, worked) {
		return nil
	}
	return fmt.Errorf("nothing could be refreshed; the first failure was: %s", results[0].Error)
}

func (d Dataset) refresh(ctx context.Context, s SeriesStore, today domain.Date) (int, error) {
	series, err := d.fetch(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, name := range slices.Sorted(maps.Keys(series)) {
		added, err := s.SaveObservations(ctx, name, series[name], today)
		if err != nil {
			return total, fmt.Errorf("store %s: %w", name, err)
		}
		total += added
	}
	return total, nil
}
