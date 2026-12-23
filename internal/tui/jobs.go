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
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/outline"
)

// Service is what the interface needs.
type Service interface {
	Follow(ctx context.Context, ticker, cik string) (app.Company, error)
	Companies(ctx context.Context) ([]app.Company, error)
	Refresh(ctx context.Context) ([]app.Refreshed, error)
	ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error)
	Compare(ctx context.Context, tickers ...string) (app.Comparison, error)
	Preview(ctx context.Context, tickers ...string) (app.Comparison, error)
	Changes(ctx context.Context) (domain.Changes, error)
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
	news
	status string
	err    error
	then   func(Model) (Model, tea.Cmd) // more work, or nil
}

// looked is the outcome of looking for new results in the background.
type looked struct {
	news
	after int // how much work had finished when the look began
}

// news is what was read from the store, and its marks at the time.
type news struct {
	change change
	marks  domain.Changes
}

// jobs turns use cases into commands.
type jobs struct {
	ctx     context.Context // of the program; Bubble Tea has no other way to end commands
	service Service
}

// read reads everything that is kept.
func (j jobs) read() (news, error) {
	marks, err := j.service.Changes(j.ctx) // before the rest, so that a later change is noticed
	if err != nil {
		return news{}, err
	}
	companies, err := j.service.Companies(j.ctx)
	if err != nil {
		return news{}, err
	}
	review, err := j.service.Review(j.ctx)
	if err != nil {
		return news{}, err
	}
	calculations, notes := map[string][]app.Calculation{}, map[string][]app.Note{}
	for _, s := range append(tickers(companies), app.USMarket) {
		if calculations[s], err = j.service.Calculations(j.ctx, s); err != nil {
			return news{}, err
		}
		if notes[s], err = j.service.Notes(j.ctx, s); err != nil {
			return news{}, err
		}
	}
	return news{func(s outline.State) outline.State {
		s.Companies, s.Review, s.Calculations, s.Notes = companies, review, calculations, notes
		s.Kinds, s.Evidence = j.service.Kinds(), j.service.Evidence()
		return s
	}, marks}, nil
}

func tickers(companies []app.Company) []string {
	var out []string
	for _, c := range companies {
		out = append(out, c.Ticker)
	}
	return out
}

// done reads the store after work, and adds the work's own change and outcome.
func (j jobs) done(own change, status string, err error, then func(Model) (Model, tea.Cmd)) finished {
	n, readErr := j.read()
	n.change = both(own, n.change)
	return finished{n, status, errors.Join(err, readErr), then}
}

func (j jobs) open() tea.Cmd {
	return func() tea.Msg { return j.done(nil, "", nil, Model.preview) }
}

// look reads the store if it changed since the marks were made. Forecasts are worked out
// again only if something they use has changed.
func (j jobs) look(since domain.Changes, after int) tea.Cmd {
	return func() tea.Msg {
		nothing := looked{news{nil, since}, after}
		now, err := j.service.Changes(j.ctx)
		if err != nil || now == since {
			return nothing // a problem would show when the user next does something
		}
		n, err := j.read()
		if err != nil {
			return nothing
		}
		if n.marks.Inputs != since.Inputs {
			n.change = both(n.change, j.forecasts(j.service.Preview))
		}
		return looked{n, after}
	}
}

type forecaster func(ctx context.Context, tickers ...string) (app.Comparison, error)

// forecasts returns the change that sets the analyses of the companies, or of all.
func (j jobs) forecasts(run forecaster, only ...string) change {
	c, err := run(j.ctx, only...)
	return func(s outline.State) outline.State {
		about := only
		if len(about) == 0 {
			about = tickers(s.Companies)
		}
		s.Analyses, s.Problems = copied(s.Analyses), copied(s.Problems)
		for _, t := range about {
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
}

// analyse works out forecasts of the companies, or of all if none is named.
func (j jobs) analyse(run forecaster, only ...string) tea.Cmd {
	return func() tea.Msg { return j.done(j.forecasts(run, only...), "", nil, nil) }
}

func both(a, b change) change {
	if a == nil {
		return b
	}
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
			return j.done(nil, "", err, nil)
		}
		return j.done(nil, "Following "+c.Name+" · press u to fetch its data", nil, nil)
	}
}

func (j jobs) refresh() tea.Cmd {
	return func() tea.Msg {
		sources, err := j.service.Refresh(j.ctx)
		update := func(s outline.State) outline.State {
			s.Sources = sources
			return s
		}
		return j.done(update, "Updated · see Data for each source", err, func(m Model) (Model, tea.Cmd) {
			return m.keep()
		})
	}
}

func (j jobs) importPrices(ticker, path string) tea.Cmd {
	return func() tea.Msg {
		n, err := j.importFile(ticker, path)
		if err != nil {
			return j.done(nil, "", err, nil)
		}
		return j.done(nil, fmt.Sprintf("%s · %d prices are new or changed", ticker, n), nil, func(m Model) (Model, tea.Cmd) {
			return m.keep(ticker)
		})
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

// calculate runs calculations, and then keeps a forecast of the company if asked.
func (j jobs) calculate(subject string, forecast bool, kinds ...string) tea.Cmd {
	return func() tea.Msg {
		done, failed := j.service.CalculateAll(j.ctx, subject, kinds...)
		var err error
		if len(failed) > 0 {
			err = errors.New(strings.Join(failed, "\n"))
		}
		var then func(Model) (Model, tea.Cmd)
		if forecast {
			then = func(m Model) (Model, tea.Cmd) { return m.keep(subject) }
		}
		return j.done(nil, fmt.Sprintf("%s · %d calculations done", subject, len(done)), err, then)
	}
}
