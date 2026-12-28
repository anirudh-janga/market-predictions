package app

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/quotes"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

type updateStore interface {
	companyFinder
	SeriesStore
	Companies(ctx context.Context) ([]domain.Listing, error)
	SaveQuotes(ctx context.Context, t domain.Ticker, quotes []domain.Quote) (int, error)
	SaveAttempts(ctx context.Context, attempts []domain.Attempt) error
	Histories(ctx context.Context) ([]domain.History, error)
}

type accountRegistry interface {
	Accounts(ctx context.Context, cik domain.CIK) (map[series.Item][]timeline.Observation, error)
}

// Exchange publishes share prices, to users who have an account there.
type Exchange interface {
	Needs() string // what the user must do first; empty once that is done
	Authorize(ctx context.Context, token string) error
	Fetch(ctx context.Context, t domain.Ticker, first, last domain.Date) ([]domain.Quote, error)
}

// stateful tells whether calculations can run.
type stateful interface{ State() compute.State }

// updates holds the use cases that bring in data and say how fresh it is.
type updates struct {
	store    updateStore
	registry accountRegistry
	exchange Exchange
	worker   stateful
	research []Dataset
	clock    clock
}

// ImportPrices stores the prices of a followed company from a CSV file and returns how
// many were new or changed.
func (s updates) ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return 0, err
	}
	if _, err := followed(ctx, s.store, t); err != nil {
		return 0, err
	}
	prices, err := quotes.ReadCSV(csv)
	if err != nil {
		return 0, err
	}
	return s.store.SaveQuotes(ctx, t, prices)
}

// SetPriceToken checks and keeps the token with which prices are downloaded from now on.
func (s updates) SetPriceToken(ctx context.Context, token string) error {
	return s.exchange.Authorize(ctx, token)
}

// priceHistory is how far back prices are fetched: enough for ten years of past ratios.
const priceHistoryMonths = 126

// Refresh downloads the research data and, for every followed company, accounts and
// prices, and keeps what it did for Status. Each source that fails is named in the result and
// does not stop the others; there is an error only if every one failed, or the outcome could
// not be kept.
func (s updates) Refresh(ctx context.Context) ([]Refreshed, error) {
	listings, err := s.store.Companies(ctx)
	if err != nil {
		return nil, err
	}
	return s.refresh(ctx, s.research, listings, nil)
}

// RefreshCompany is Refresh for one followed company. It leaves out research data that was
// already updated today, so that companies can be added one after another.
func (s updates) RefreshCompany(ctx context.Context, ticker string, watch Watch) ([]Refreshed, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return nil, err
	}
	l, err := followed(ctx, s.store, t)
	if err != nil {
		return nil, err
	}
	histories, err := s.store.Histories(ctx)
	if err != nil {
		return nil, err
	}
	isCurrent := func(d Dataset) bool {
		return slices.ContainsFunc(histories, func(h domain.History) bool {
			day, ok := h.Updated()
			return h.Source() == d.name && ok && day == s.clock.today()
		})
	}
	return s.refresh(ctx, slices.DeleteFunc(slices.Clone(s.research), isCurrent), []domain.Listing{l}, watch)
}

func (s updates) refresh(ctx context.Context, research []Dataset, listings []domain.Listing, watch Watch) ([]Refreshed, error) {
	datasets := slices.Clone(research)
	for _, l := range listings {
		datasets = append(datasets, Dataset{accountsOf(l.Ticker()), func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
			return s.accounts(ctx, l.CIK())
		}})
	}
	for _, d := range datasets {
		watch.tell(d.name, Waiting)
	}
	for _, l := range listings {
		watch.tell(pricesOf(l.Ticker()), Waiting)
	}
	out := refreshAll(ctx, s.store, s.clock.today(), datasets, watch)
	for i, l := range listings {
		out[len(research)+i].Ticker = l.Ticker().String()
	}
	for _, l := range listings {
		watch.tell(pricesOf(l.Ticker()), Running)
		prices := s.refreshPrices(ctx, l.Ticker())
		watch.ended(prices.Dataset, prices.Error)
		out = append(out, prices)
	}
	return out, errors.Join(allFailed(out), s.remember(ctx, out))
}

func (s updates) accounts(ctx context.Context, cik domain.CIK) (map[timeline.Name][]timeline.Observation, error) {
	items, err := s.registry.Accounts(ctx, cik)
	if err != nil {
		return nil, err
	}
	out := map[timeline.Name][]timeline.Observation{}
	for _, i := range slices.Sorted(maps.Keys(items)) {
		if len(items[i]) > 0 {
			out[series.Account(cik, i)] = items[i]
		}
	}
	return out, nil
}

func (s updates) refreshPrices(ctx context.Context, t domain.Ticker) Refreshed {
	out := Refreshed{Dataset: pricesOf(t), Ticker: t.String()}
	prices, err := s.exchange.Fetch(ctx, t, s.clock.today().AddMonths(-priceHistoryMonths), s.clock.today())
	if err != nil {
		out.Error = err.Error() + "; a price file can be imported instead"
		return out
	}
	if out.Added, err = s.store.SaveQuotes(ctx, t, prices); err != nil {
		out.Error = err.Error()
	}
	return out
}
