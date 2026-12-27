package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
)

type companyStore interface {
	companyFinder
	SaveCompany(ctx context.Context, l domain.Listing) error
	RemoveCompany(ctx context.Context, t domain.Ticker) error
	Companies(ctx context.Context) ([]domain.Listing, error)
}

type companyRegistry interface {
	Find(ctx context.Context, t domain.Ticker) (domain.CIK, error)
	Company(ctx context.Context, cik domain.CIK) (sec.Company, error)
}

// companies holds the use cases that choose which companies to follow.
type companies struct {
	store    companyStore
	registry companyRegistry
}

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
func (s companies) Follow(ctx context.Context, ticker, cik string) (Company, error) {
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

// Unfollow stops following a company. Its data, forecasts, notes and opinions are kept, so
// past forecasts still count and following it again brings everything back.
func (s companies) Unfollow(ctx context.Context, ticker string) error {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return err
	}
	return s.store.RemoveCompany(ctx, t)
}

func (s companies) number(ctx context.Context, t domain.Ticker, cik string) (domain.CIK, error) {
	if cik != "" {
		return domain.ParseCIK(cik)
	}
	number, err := s.registry.Find(ctx, t)
	if errors.Is(err, sec.ErrNeedsContact) {
		return number, fmt.Errorf("%w; give the company's SEC number (CIK) instead, from https://www.sec.gov/search-filings", err)
	}
	return number, err
}

// Companies lists those followed.
func (s companies) Companies(ctx context.Context) ([]Company, error) {
	listings, err := s.store.Companies(ctx)
	out := make([]Company, len(listings))
	for i, l := range listings {
		out[i] = describe(l)
	}
	return out, err
}

// companyFinder finds a followed company.
type companyFinder interface {
	Company(ctx context.Context, t domain.Ticker) (domain.Listing, error)
}

// followed returns a company, or advice to follow it first.
func followed(ctx context.Context, all companyFinder, t domain.Ticker) (domain.Listing, error) {
	l, err := all.Company(ctx, t)
	if err != nil {
		return domain.Listing{}, fmt.Errorf("%w; follow it first", err)
	}
	return l, nil
}

// parseSubject returns the subject in its usual form, and the ticker if it is a company.
func parseSubject(subject string) (string, *domain.Ticker, error) {
	if strings.EqualFold(subject, USMarket) {
		return USMarket, nil, nil
	}
	t, err := domain.NewTicker(subject)
	if err != nil {
		return "", nil, err
	}
	return t.String(), &t, nil
}

// followedSubject returns the subject in its usual form, and the ticker if it is a company. The
// company must be followed.
func followedSubject(ctx context.Context, all companyFinder, name string) (string, *domain.Ticker, error) {
	name, ticker, err := parseSubject(name)
	if err == nil && ticker != nil {
		_, err = followed(ctx, all, *ticker)
	}
	return name, ticker, err
}
