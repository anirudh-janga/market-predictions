package app

import (
	"context"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Source is where data comes from, with what the last attempt to update it did.
type Source struct {
	Refreshed
	Tried   string // day of that attempt; empty if none is known
	Updated string // day of the last one that worked; empty if none is known
}

// Freshness says how old the downloaded data is.
type Freshness struct {
	Sources int
	Failed  int // sources of which the last update failed
	Untried int // sources with no known update
	Known   bool
	Days    int // since the update of the source that has waited longest, if any is known
}

// Status is the state of the data and of the worker.
type Status struct {
	Sources []Source // in the order in which they are updated
	Data    Freshness
	Worker  compute.State
}

// New returns the companies of which nothing was ever downloaded, by ticker.
func (s Status) New() []string {
	var out []string
	tried := map[string]bool{}
	for _, r := range s.Sources {
		if r.Ticker != "" && !slices.Contains(out, r.Ticker) {
			out = append(out, r.Ticker)
		}
		tried[r.Ticker] = tried[r.Ticker] || r.Tried != ""
	}
	return slices.DeleteFunc(out, func(t string) bool { return tried[t] })
}

// Status returns the state of every source in use, and of the worker. It is cheap enough to
// ask every few seconds, and starts nothing.
func (s updates) Status(ctx context.Context) (Status, error) {
	listings, err := s.store.Companies(ctx)
	if err != nil {
		return Status{}, err
	}
	kept, err := s.store.Histories(ctx)
	if err != nil {
		return Status{}, err
	}
	known := map[string]domain.History{}
	for _, h := range kept {
		known[h.Source()] = h
	}
	out := Status{Worker: s.worker.State()}
	for _, r := range s.sources(listings) {
		h, tried := known[r.Dataset]
		out.Sources = append(out.Sources, source(r, h, tried))
		out.Data = out.Data.with(h, tried, s.clock.today())
	}
	return out, nil
}

// sources names everything that a refresh updates.
func (s updates) sources(listings []domain.Listing) []Refreshed {
	var out []Refreshed
	for _, d := range s.research {
		out = append(out, Refreshed{Dataset: d.name})
	}
	for _, name := range []func(domain.Ticker) string{accountsOf, pricesOf} {
		for _, l := range listings {
			out = append(out, Refreshed{Dataset: name(l.Ticker()), Ticker: l.Ticker().String()})
		}
	}
	return out
}

func accountsOf(t domain.Ticker) string { return t.String() + " accounts" }
func pricesOf(t domain.Ticker) string   { return t.String() + " prices" }

func source(r Refreshed, h domain.History, tried bool) Source {
	if !tried {
		return Source{Refreshed: r}
	}
	r.Added, r.Error = h.Added(), h.Problem()
	out := Source{Refreshed: r, Tried: h.Day().String()}
	if day, ok := h.Updated(); ok {
		out.Updated = day.String()
	}
	return out
}

func (f Freshness) with(h domain.History, tried bool, today domain.Date) Freshness {
	f.Sources++
	if !tried {
		f.Untried++
		return f
	}
	if h.Problem() != "" {
		f.Failed++
	}
	if day, ok := h.Updated(); ok {
		f.Known, f.Days = true, max(f.Days, today.DaysSince(day))
	}
	return f
}

// remember keeps what a refresh did. One that was interrupted is not kept, because its
// failures say nothing about the sources.
func (s updates) remember(ctx context.Context, results []Refreshed) error {
	if ctx.Err() != nil {
		return nil
	}
	var attempts []domain.Attempt
	for _, r := range results {
		a, err := domain.NewAttempt(r.Dataset, s.clock.today(), r.Added, r.Error)
		if err != nil {
			return err
		}
		attempts = append(attempts, a)
	}
	return s.store.SaveAttempts(ctx, attempts)
}
