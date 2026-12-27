package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/quotes"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Notice comes before every result.
const Notice = "An experiment, for fun. Not financial advice; do not use it for financial benefit."

// Store keeps everything the service knows.
type Store interface {
	SeriesStore
	SaveQuotes(ctx context.Context, t domain.Ticker, quotes []domain.Quote) (int, error)
	Quotes(ctx context.Context, t domain.Ticker, until domain.Date) ([]domain.Quote, error)
	SaveCompany(ctx context.Context, l domain.Listing) error
	Company(ctx context.Context, t domain.Ticker) (domain.Listing, error)
	Companies(ctx context.Context) ([]domain.Listing, error)
	SaveForecasts(ctx context.Context, forecasts []domain.Forecast) (int, error)
	Forecasts(ctx context.Context) ([]domain.Forecast, error)
	SaveCalculation(ctx context.Context, c domain.Calculation) error
	Calculation(ctx context.Context, key string) (domain.Calculation, error)
	Calculations(ctx context.Context, subject string) ([]domain.Calculation, error)
	Changes(ctx context.Context) (domain.Changes, error)
	SaveNote(ctx context.Context, n domain.Note) (bool, error)
	Notes(ctx context.Context, subject string) ([]domain.Note, error)
	SaveAttempts(ctx context.Context, attempts []domain.Attempt) error
	Histories(ctx context.Context) ([]domain.History, error)
	SaveOpinion(ctx context.Context, o domain.Opinion) (bool, error)
	Opinions(ctx context.Context, t domain.Ticker) ([]domain.Opinion, error)
}

// Registry publishes company accounts.
type Registry interface {
	Find(ctx context.Context, t domain.Ticker) (domain.CIK, error)
	Company(ctx context.Context, cik domain.CIK) (sec.Company, error)
	Accounts(ctx context.Context, cik domain.CIK) (map[series.Item][]timeline.Observation, error)
}

// Exchange publishes share prices.
type Exchange interface {
	Fetch(ctx context.Context, t domain.Ticker, first, last domain.Date) ([]domain.Quote, error)
}

// Worker is a calculator with the version of its scripts. Results of another version are
// calculated again.
type Worker struct {
	Calculator
	Version string
}

// Service offers every use case. It is safe for concurrent use.
type Service struct {
	store    Store
	registry Registry
	exchange Exchange
	worker   Worker
	research []Dataset
	evidence evidence.Report
	now      func() time.Time
}

// NewService connects the service to where data is kept and where it comes from.
func NewService(s Store, r Registry, e Exchange, w Worker, research []Dataset, found evidence.Report, now func() time.Time) *Service {
	return &Service{s, r, e, w, research, found, now}
}

func (s *Service) today() domain.Date { return domain.DateOf(s.now()) }

// Company identifies a followed company.
type Company struct {
	Ticker string `json:"ticker"`
	Name   string `json:"name"`
	CIK    string `json:"cik"`
}

func describe(l domain.Listing) Company {
	return Company{l.Ticker().String(), l.Name(), l.CIK().String()}
}

// Follow adds a company. The number the SEC gave it may be left empty if the user has
// given the SEC a contact address, because then it can be looked up.
func (s *Service) Follow(ctx context.Context, ticker, cik string) (Company, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return Company{}, err
	}
	number, err := s.number(ctx, t, cik)
	if err != nil {
		return Company{}, fmt.Errorf("follow %s: %w", t, err)
	}
	found, err := s.registry.Company(ctx, number)
	if err != nil {
		return Company{}, fmt.Errorf("follow %s: %w", t, err)
	}
	if !slices.Contains(found.Tickers(), t) {
		return Company{}, fmt.Errorf("follow %s: number %s belongs to %s, with tickers %v", t, number, found.Name(), found.Tickers())
	}
	l := domain.NewListing(t, number, found.Name())
	if err := s.store.SaveCompany(ctx, l); err != nil {
		return Company{}, err
	}
	return describe(l), nil
}

func (s *Service) number(ctx context.Context, t domain.Ticker, cik string) (domain.CIK, error) {
	if cik != "" {
		return domain.ParseCIK(cik)
	}
	number, err := s.registry.Find(ctx, t)
	if errors.Is(err, sec.ErrNeedsContact) {
		return number, fmt.Errorf("%w; give the company's SEC number (CIK) instead, from https://www.sec.gov/search-filings", err)
	}
	return number, err
}

// Changes returns marks that differ once stored data has changed, also by another program.
func (s *Service) Changes(ctx context.Context) (domain.Changes, error) { return s.store.Changes(ctx) }

// Companies lists those followed.
func (s *Service) Companies(ctx context.Context) ([]Company, error) {
	listings, err := s.store.Companies(ctx)
	out := make([]Company, len(listings))
	for i, l := range listings {
		out[i] = describe(l)
	}
	return out, err
}

// followed returns a company, or advice to follow it first.
func (s *Service) followed(ctx context.Context, t domain.Ticker) (domain.Listing, error) {
	l, err := s.store.Company(ctx, t)
	if err != nil {
		return domain.Listing{}, fmt.Errorf("%w; follow it first", err)
	}
	return l, nil
}

// ImportPrices stores the prices of a followed company from a CSV file and returns how
// many were new or changed.
func (s *Service) ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return 0, err
	}
	if _, err := s.followed(ctx, t); err != nil {
		return 0, err
	}
	prices, err := quotes.ReadCSV(csv)
	if err != nil {
		return 0, err
	}
	return s.store.SaveQuotes(ctx, t, prices)
}

// priceHistory is how far back prices are fetched: enough for ten years of past ratios.
const priceHistoryMonths = 126

// Refresh downloads the research data and, for every followed company, accounts and
// prices, and keeps what it did for Status. Each source that fails is named in the result and
// does not stop the others; there is an error only if every one failed, or the outcome could
// not be kept.
func (s *Service) Refresh(ctx context.Context) ([]Refreshed, error) {
	listings, err := s.store.Companies(ctx)
	if err != nil {
		return nil, err
	}
	datasets := slices.Clone(s.research)
	for _, l := range listings {
		datasets = append(datasets, Dataset{accountsOf(l.Ticker()), func(ctx context.Context) (map[timeline.Name][]timeline.Observation, error) {
			return s.accounts(ctx, l.CIK())
		}})
	}
	out := refreshAll(ctx, s.store, s.today(), datasets)
	for i, l := range listings {
		out[len(s.research)+i].Ticker = l.Ticker().String()
	}
	for _, l := range listings {
		out = append(out, s.refreshPrices(ctx, l.Ticker()))
	}
	return out, errors.Join(allFailed(out), s.remember(ctx, out))
}

func (s *Service) accounts(ctx context.Context, cik domain.CIK) (map[timeline.Name][]timeline.Observation, error) {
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

func (s *Service) refreshPrices(ctx context.Context, t domain.Ticker) Refreshed {
	out := Refreshed{Dataset: pricesOf(t), Ticker: t.String()}
	prices, err := s.exchange.Fetch(ctx, t, s.today().AddMonths(-priceHistoryMonths), s.today())
	if err != nil {
		out.Error = err.Error() + "; a price file can be imported instead"
		return out
	}
	if out.Added, err = s.store.SaveQuotes(ctx, t, prices); err != nil {
		out.Error = err.Error()
	}
	return out
}
