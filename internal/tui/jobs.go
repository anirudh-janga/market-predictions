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
	Unfollow(ctx context.Context, ticker string) error
	RefreshCompany(ctx context.Context, ticker string, watch app.Watch) ([]app.Refreshed, error)
	SetPriceToken(ctx context.Context, token string) error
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
	keep   []string // the stocks to make and keep a forecast of
	retry  bool     // what could not be updated may work now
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
	track   *tracker // of the one piece of work that the user waits for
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
	return finished{news: n, status: status, err: errors.Join(err, readErr), keep: keep}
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

// predict makes forecasts of the companies, and keeps some of them for review.
func (j jobs) predict(keep, preview []string) tea.Cmd {
	return func() tea.Msg {
		var made change
		for _, one := range []struct {
			run   forecaster
			about []string
		}{{j.service.Compare, keep}, {j.service.Preview, preview}} {
			if len(one.about) == 0 {
				continue
			}
			name := strings.Join(one.about, ", ")
			j.track.set(predict, name, app.Running)
			made = both(made, j.forecasts(one.run, one.about))
			j.track.set(predict, name, app.Done)
		}
		return j.done(made, "", nil)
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

func (j jobs) add(ticker, cik string) tea.Cmd {
	return func() tea.Msg {
		j.track.set(lookUp, ticker, app.Running)
		c, err := j.service.Follow(j.ctx, ticker, cik)
		j.track.set(lookUp, ticker, ending(err != nil))
		if err != nil {
			return j.done(nil, "", err)
		}
		return j.analysed(c.Ticker)
	}
}

func (j jobs) remove(ticker string) tea.Cmd {
	return func() tea.Msg {
		if err := j.service.Unfollow(j.ctx, ticker); err != nil {
			return j.done(nil, "", err)
		}
		return j.done(nil, "Removed "+ticker+" · its past forecasts are kept", nil)
	}
}

func (j jobs) analyse(ticker string) tea.Cmd {
	return func() tea.Msg { return j.analysed(ticker) }
}

// analysed downloads what is new about a company and calculates everything. The forecast
// follows.
func (j jobs) analysed(ticker string) finished {
	j.plan(ticker)
	sources, err := j.service.RefreshCompany(j.ctx, ticker, j.watchDownload)
	return j.done(j.calculate(ticker), outcome(ticker, sources), err, updated(sources)...)
}

// market calculates everything about the US market from what is stored.
func (j jobs) market() tea.Cmd {
	return func() tea.Msg {
		j.plan(app.USMarket)
		return j.done(j.calculate(app.USMarket), "US market · calculated", nil)
	}
}

// outcome says how the downloads went, and where to read why any failed.
func outcome(ticker string, sources []app.Refreshed) string {
	failed := 0
	for _, s := range sources {
		if s.Error != "" {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Sprintf("%s · %d of %d downloads failed, see its page", ticker, failed, len(sources))
	}
	return ticker + " · updated"
}

// plan shows the calculations that follow the downloads, so that it is clear what is left.
func (j jobs) plan(subjects ...string) {
	for _, subject := range subjects {
		for _, k := range j.service.Kinds() {
			j.track.set(calculate, calculationOf(subject, k), app.Waiting)
		}
	}
}

func (j jobs) watchDownload(source string, p app.Progress) { j.track.set(download, source, p) }

func calculationOf(subject string, k app.Kind) string {
	return subject + " " + strings.ToLower(k.Title)
}

func ending(failed bool) app.Progress {
	if failed {
		return app.Failed
	}
	return app.Done
}

// calculate runs every calculation about the subjects, and returns the change that says
// which could not be done.
func (j jobs) calculate(subjects ...string) change {
	failures := map[string][]string{}
	for _, subject := range subjects {
		for _, k := range j.service.Kinds() {
			name := calculationOf(subject, k)
			j.track.set(calculate, name, app.Running)
			_, failed := j.service.CalculateAll(j.ctx, subject, k.Name)
			j.track.set(calculate, name, ending(len(failed) > 0))
			failures[subject] = append(failures[subject], failed...)
		}
	}
	return func(s outline.State) outline.State {
		s.Failures = copied(s.Failures)
		maps.Copy(s.Failures, failures)
		return s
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

func (j jobs) setToken(token string) tea.Cmd {
	return func() tea.Msg {
		if err := j.service.SetPriceToken(j.ctx, token); err != nil {
			return j.done(nil, "", err)
		}
		out := j.done(nil, "The token works", nil)
		out.retry = true
		return out
	}
}

func (j jobs) importPrices(ticker, path string) tea.Cmd {
	return func() tea.Msg {
		j.plan(ticker)
		n, err := j.importFile(ticker, path)
		if err != nil {
			return j.done(nil, "", err)
		}
		return j.done(j.calculate(ticker), fmt.Sprintf("%s · %d prices are new or changed", ticker, n), nil, ticker)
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
