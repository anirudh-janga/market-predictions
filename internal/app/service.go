package app

import (
	"context"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// Notice comes before every result.
const Notice = "An experiment, for fun. Not financial advice; do not use it for financial benefit."

// ShortNotice stands for Notice once the user has read and folded it.
const ShortNotice = "Not financial advice"

// Store keeps everything the service knows. Each group of use cases asks for its own part.
type Store interface {
	companyStore
	updateStore
	forecastStore
	calculationStore
	findingStore
	Changes(ctx context.Context) (domain.Changes, error)
}

// Registry publishes companies and their accounts.
type Registry interface {
	companyRegistry
	accountRegistry
}

// Service offers every use case. It only joins the groups of them, which know nothing of
// one another. It is safe for concurrent use.
type Service struct {
	companies
	updates
	forecasts
	calculations
	findings
	store Store
}

// NewService connects the service to where data is kept and where it comes from.
func NewService(s Store, r Registry, e Exchange, w Worker, x Expert, research []Dataset, found evidence.Report, now func() time.Time) *Service {
	return &Service{
		companies:    companies{s, r},
		updates:      updates{s, r, e, w, research, now},
		forecasts:    forecasts{s, found, x, now},
		calculations: calculations{s, w, now},
		findings:     findings{s, now},
		store:        s,
	}
}

// Changes returns marks that differ once stored data has changed, also by another program.
func (s *Service) Changes(ctx context.Context) (domain.Changes, error) { return s.store.Changes(ctx) }

// clock tells the time.
type clock func() time.Time

func (c clock) today() domain.Date { return domain.DateOf(c()) }
