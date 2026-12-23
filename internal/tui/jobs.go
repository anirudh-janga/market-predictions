package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/outline"
)

// Service is what the interface needs.
type Service interface {
	Follow(ctx context.Context, ticker, cik string) (app.Company, error)
	Companies(ctx context.Context) ([]app.Company, error)
	Refresh(ctx context.Context) ([]app.Refreshed, error)
	ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error)
	Compare(ctx context.Context, tickers ...string) (app.Comparison, error)
	Kinds() []app.Kind
	CalculateAll(ctx context.Context, subject string, kinds ...string) (done []app.Calculation, failed []string)
	Calculations(ctx context.Context, subject string) ([]app.Calculation, error)
	Notes(ctx context.Context, subject string) ([]app.Note, error)
	Evidence() app.Evidence
	Review(ctx context.Context) (app.Review, error)
}

// change updates what is known. It copies maps, because earlier states share them.
type change func(outline.State) outline.State

// finished is the outcome of work that the user waits for.
type finished struct {
	change  change
	status  string
	err     error
	analyse func(outline.State) []string // the companies whose analysis is now out of date
}

// looked is the outcome of looking for new results in the background.
type looked struct{ change change }

// jobs turns use cases into commands.
type jobs struct {
	ctx     context.Context // of the program; Bubble Tea has no other way to end commands
	service Service
}

// stored reads everything that is kept.
func (j jobs) stored() (change, error) {
	companies, err := j.service.Companies(j.ctx)
	if err != nil {
		return nil, err
	}
	review, err := j.service.Review(j.ctx)
	if err != nil {
		return nil, err
	}
	calculations, notes := map[string][]app.Calculation{}, map[string][]app.Note{}
	subjects := []string{app.USMarket}
	for _, c := range companies {
		subjects = append(subjects, c.Ticker)
	}
	for _, s := range subjects {
		if calculations[s], err = j.service.Calculations(j.ctx, s); err != nil {
			return nil, err
		}
		if notes[s], err = j.service.Notes(j.ctx, s); err != nil {
			return nil, err
		}
	}
	return func(s outline.State) outline.State {
		s.Companies, s.Review, s.Calculations, s.Notes = companies, review, calculations, notes
		s.Kinds, s.Evidence = j.service.Kinds(), j.service.Evidence()
		return s
	}, nil
}

func (j jobs) open() tea.Cmd { return j.then("", nil, unanalysed) }

// then reads what is stored after work has ended.
func (j jobs) then(status string, err error, analyse func(outline.State) []string) tea.Cmd {
	return func() tea.Msg {
		c, readErr := j.stored()
		return finished{c, status, errors.Join(err, readErr), analyse}
	}
}

func (j jobs) look() tea.Cmd {
	return func() tea.Msg {
		c, _ := j.stored() // a problem would show when the user next does something
		return looked{c}
	}
}

// unanalysed returns the companies that have neither an analysis nor a known problem.
func unanalysed(s outline.State) []string {
	var out []string
	for _, c := range s.Companies {
		_, known := s.Analyses[c.Ticker]
		if !known && s.Problems[c.Ticker] == "" {
			out = append(out, c.Ticker)
		}
	}
	return out
}

func everyCompany(s outline.State) []string {
	var out []string
	for _, c := range s.Companies {
		out = append(out, c.Ticker)
	}
	return out
}

func only(ticker string) func(outline.State) []string {
	return func(outline.State) []string { return []string{ticker} }
}

func (j jobs) analyse(tickers []string) tea.Cmd {
	return func() tea.Msg {
		c, err := j.service.Compare(j.ctx, tickers...)
		update := func(s outline.State) outline.State {
			s.Analyses, s.Problems = copied(s.Analyses), copied(s.Problems)
			for _, t := range tickers {
				delete(s.Analyses, t)
				delete(s.Problems, t)
				if err != nil {
					s.Problems[t] = err.Error()
				}
			}
			for _, a := range c.Companies {
				s.Analyses[a.Company.Ticker] = a
			}
			for _, f := range c.Failed {
				s.Problems[f.Ticker] = f.Reason
			}
			return s
		}
		stored, readErr := j.stored() // the forecasts just kept
		return finished{change: both(update, stored), err: errors.Join(err, readErr)}
	}
}

func both(a, b change) change {
	if b == nil {
		return a
	}
	return func(s outline.State) outline.State { return b(a(s)) }
}

func copied[V any](m map[string]V) map[string]V {
	out := map[string]V{}
	maps.Copy(out, m)
	return out
}

func (j jobs) follow(ticker, cik string) tea.Cmd {
	return func() tea.Msg {
		c, err := j.service.Follow(j.ctx, ticker, cik)
		if err != nil {
			return finished{err: err}
		}
		return j.then("Following "+c.Name+" · press u to fetch its data", nil, nil)()
	}
}

func (j jobs) refresh() tea.Cmd {
	return func() tea.Msg {
		sources, err := j.service.Refresh(j.ctx)
		stored, readErr := j.stored()
		update := func(s outline.State) outline.State {
			s.Sources = sources
			return s
		}
		return finished{both(update, stored), "Updated · see Data for each source", errors.Join(err, readErr), everyCompany}
	}
}

func (j jobs) importPrices(ticker, path string) tea.Cmd {
	return func() tea.Msg {
		n, err := j.importFile(ticker, path)
		if err != nil {
			return finished{err: err}
		}
		return finished{status: fmt.Sprintf("%s · %d prices are new or changed", ticker, n), analyse: only(ticker)}
	}
}

func (j jobs) importFile(ticker, path string) (int, error) {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return 0, err
		}
		path = filepath.Join(home, rest)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	return j.service.ImportPrices(j.ctx, ticker, f)
}

func (j jobs) calculate(subject string, kinds ...string) tea.Cmd {
	return func() tea.Msg {
		done, failed := j.service.CalculateAll(j.ctx, subject, kinds...)
		var err error
		if len(failed) > 0 {
			err = errors.New(strings.Join(failed, " · "))
		}
		return j.then(fmt.Sprintf("%s · %d calculations done", subject, len(done)), err, nil)()
	}
}
