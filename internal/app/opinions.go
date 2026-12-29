package app

import (
	"context"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Opinion is an agent's conclusion about a company, shown beside the forecast. No forecast
// uses it.
type Opinion struct {
	Ticker string `json:"ticker"`
	Made   string `json:"made"`
	Author string `json:"author"` // the program that the agent runs in
	Lean   string `json:"lean"`   // bearish, neutral or bullish
	Text   string `json:"text"`
	// Current is false once the quarter that the opinion is about has passed.
	Current bool `json:"current"`
}

// AddOpinion keeps an agent's conclusion about a followed company, and reports whether it
// is new.
func (s findings) AddOpinion(ctx context.Context, ticker, lean, text, author string) (bool, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return false, err
	}
	if _, err := followed(ctx, s.store, t); err != nil {
		return false, err
	}
	o, err := domain.NewOpinion(t, lean, text, author, s.clock.today())
	if err != nil {
		return false, err
	}
	return s.store.SaveOpinion(ctx, o)
}

// Opinions returns what agents concluded about a followed company, newest first.
func (s findings) Opinions(ctx context.Context, ticker string) ([]Opinion, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return nil, err
	}
	if _, err := followed(ctx, s.store, t); err != nil {
		return nil, err
	}
	kept, err := s.store.Opinions(ctx, t)
	var out []Opinion
	for _, o := range kept {
		out = append(out, Opinion{o.Ticker().String(), o.Made().String(), o.Author(), o.Lean(), o.Text(), s.clock.today().Before(o.Due())})
	}
	return out, err
}
