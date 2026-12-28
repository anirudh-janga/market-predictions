package app

import (
	"context"
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Agent is an AI agent that researches a company. It stores what it finds by itself, and
// its last words are returned.
type Agent interface {
	Research(ctx context.Context, t domain.Ticker, watch func(doing string)) (string, error)
}

// Researcher starts agents for the user.
type Researcher struct {
	service *Service
	agent   Agent
}

// NewResearcher connects an agent to the service that keeps what it finds.
func NewResearcher(s *Service, a Agent) *Researcher { return &Researcher{s, a} }

// Research has the agent research a followed company, which takes minutes. The function is
// told what the agent is doing. A run that leaves no opinion is an error, which says why.
func (r *Researcher) Research(ctx context.Context, ticker string, watch func(doing string)) error {
	before, err := r.service.Opinions(ctx, ticker) // refuses a company that is not followed
	if err != nil {
		return err
	}
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return err
	}
	said, err := r.agent.Research(ctx, t, watch)
	if err != nil {
		return err
	}
	after, err := r.service.Opinions(ctx, ticker)
	if err != nil {
		return err
	}
	if len(after) == len(before) {
		return fmt.Errorf("the agent gave no opinion. It said: %s", said)
	}
	return nil
}
