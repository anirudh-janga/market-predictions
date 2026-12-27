package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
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
	Browse() ([]app.Sector, error)
	Refresh(ctx context.Context) ([]app.Refreshed, error)
	ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error)
	Compare(ctx context.Context, tickers ...string) (app.Comparison, error)
	Preview(ctx context.Context, tickers ...string) (app.Comparison, error)
	Changes(ctx context.Context) (domain.Changes, error)
	Kinds() []app.Kind
	CalculateAll(ctx context.Context, subject string, kinds ...string) (done []app.Calculation, failed []string)
	Calculations(ctx context.Context, subject string) ([]app.Calculation, error)
	Notes(ctx context.Context, subject string) ([]app.Note, error)
	Opinions(ctx context.Context, ticker string) ([]app.Opinion, error)
	Evidence() app.Evidence
	Review(ctx context.Context) (app.Review, error)
	Status(ctx context.Context) (app.Status, error)
}

// change updates what is known. It copies maps, because earlier states share them.
type change func(outline.State) outline.State

// finished is the outcome of work that the user waits for.
type finished struct {
	news
	status string
	err    error
	keep   []string // the companies to make and keep a forecast of
}

// looked is the outcome of looking for new results in the background.
type looked struct {
	news
	after int // how much work had finished when the look began
}

// news is what was read from the store, and its marks at the time.
type news struct {
	change    change
	marks     domain.Changes
	companies []app.Company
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
	sectors, err := j.service.Browse()
	if err != nil {
		return news{}, err
	}
	review, err := j.service.Review(j.ctx)
	if err != nil {
		return news{}, err
	}
	status, err := j.service.Status(j.ctx)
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
	opinions := map[string][]app.Opinion{}
	for _, t := range tickers(companies) {
		if opinions[t], err = j.service.Opinions(j.ctx, t); err != nil {
			return news{}, err
		}
	}
	return news{func(s outline.State) outline.State {
		s.Companies, s.Review, s.Calculations, s.Notes = companies, review, calculations, notes
		s.Kinds, s.Evidence = j.service.Kinds(), j.service.Evidence()
		s.Opinions, s.Status = opinions, status
		s.Sectors = sectors
		return s
	}, marks, companies}, nil
}

func tickers(companies []app.Company) []string {
	var out []string
	for _, c := range companies {
		out = append(out, c.Ticker)
	}
	return out
}

// done reads the store after work, and adds the work's own change and outcome.
func (j jobs) done(own change, status string, err error, keep ...string) finished {
	n, readErr := j.read()
	n.change = both(own, n.change)
	return finished{n, status, errors.Join(err, readErr), keep}
}

func (j jobs) open() tea.Cmd {
	return func() tea.Msg { return j.done(nil, "", nil) }
}

// look reads the store if it changed since the marks were made, and otherwise only the
// status, which also changes with time. Forecasts are worked out again only if something
// they use has changed.
func (j jobs) look(since domain.Changes, after int) tea.Cmd {
	return func() tea.Msg {
		nothing := looked{news{marks: since}, after}
		now, err := j.service.Changes(j.ctx)
		if err != nil {
			return nothing // a problem would show when the user next does something
		}
		if now == since {
			return looked{news{change: j.status(), marks: since}, after}
		}
		n, err := j.read()
		if err != nil {
			return nothing
		}
		if n.marks.Inputs != since.Inputs {
			n.change = both(n.change, j.forecasts(j.service.Preview, tickers(n.companies)))
		}
		return looked{n, after}
	}
}

// status returns the change that sets the status, or none if it cannot be read.
func (j jobs) status() change {
	status, err := j.service.Status(j.ctx)
	if err != nil {
		return nil
	}
	return func(s outline.State) outline.State {
		s.Status = status
		return s
	}
}

type forecaster func(ctx context.Context, tickers ...string) (app.Comparison, error)

// forecasts returns the change that sets the analyses of the companies.
func (j jobs) forecasts(run forecaster, about []string) change {
	if len(about) == 0 {
		return nil
	}
	c, err := run(j.ctx, about...)
	return func(s outline.State) outline.State {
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

// analyse makes forecasts of the companies, and keeps some of them for review.
func (j jobs) analyse(keep, preview []string) tea.Cmd {
	return func() tea.Msg {
		return j.done(both(j.forecasts(j.service.Compare, keep), j.forecasts(j.service.Preview, preview)), "", nil)
	}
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
			return j.done(nil, "", err)
		}
		return j.done(nil, "Following "+c.Name+" · press u to fetch its data", nil)
	}
}

func (j jobs) refresh() tea.Cmd {
	return func() tea.Msg {
		sources, err := j.service.Refresh(j.ctx)
		return j.done(nil, "Updated · see Data for each source", err, updated(sources)...)
	}
}

// updated returns the companies of which every source could be updated. The first forecast
// of a day is final, so one from old data must not be kept.
func updated(sources []app.Refreshed) []string {
	var all []string
	failed := map[string]bool{}
	for _, s := range sources {
		if s.Ticker != "" && !slices.Contains(all, s.Ticker) {
			all = append(all, s.Ticker)
		}
		failed[s.Ticker] = failed[s.Ticker] || s.Error != ""
	}
	return slices.DeleteFunc(all, func(t string) bool { return failed[t] })
}

func (j jobs) importPrices(ticker, path string) tea.Cmd {
	return func() tea.Msg {
		n, err := j.importFile(ticker, path)
		if err != nil {
			return j.done(nil, "", err)
		}
		return j.done(nil, fmt.Sprintf("%s · %d prices are new or changed", ticker, n), nil, ticker)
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
		var keep []string
		if forecast {
			keep = []string{subject}
		}
		return j.done(nil, fmt.Sprintf("%s · %d calculations done", subject, len(done)), err, keep...)
	}
}
