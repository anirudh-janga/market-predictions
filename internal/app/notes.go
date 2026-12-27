package app

import (
	"context"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

type findingStore interface {
	companyFinder
	SaveNote(ctx context.Context, n domain.Note) (bool, error)
	Notes(ctx context.Context, subject string) ([]domain.Note, error)
	SaveOpinion(ctx context.Context, o domain.Opinion) (bool, error)
	Opinions(ctx context.Context, t domain.Ticker) ([]domain.Opinion, error)
}

// findings holds the use cases for what agents found elsewhere and what they conclude.
type findings struct {
	store findingStore
	clock clock
}

// Note is a finding from outside the program. No forecast uses it.
type Note struct {
	Subject string `json:"subject"`
	Made    string `json:"made"`
	Source  string `json:"source"` // web address
	Text    string `json:"text"`
}

// AddNote keeps a finding about a followed company or the market, and reports whether it
// is new.
func (s findings) AddNote(ctx context.Context, subject, text, source string) (bool, error) {
	subject, _, err := followedSubject(ctx, s.store, subject)
	if err != nil {
		return false, err
	}
	n, err := domain.NewNote(subject, text, source, s.clock.today())
	if err != nil {
		return false, err
	}
	return s.store.SaveNote(ctx, n)
}

// Notes returns what was noted about a company or the market, newest first.
func (s findings) Notes(ctx context.Context, subject string) ([]Note, error) {
	subject, _, err := followedSubject(ctx, s.store, subject)
	if err != nil {
		return nil, err
	}
	kept, err := s.store.Notes(ctx, subject)
	var out []Note
	for _, n := range kept {
		out = append(out, Note{n.Subject(), n.Made().String(), n.Source(), n.Text()})
	}
	return out, err
}
