package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
)

// jobs turns use cases into commands. Each ends in one message: an outcome or failed.
type jobs struct {
	run     func(func(context.Context) (tea.Msg, error)) tea.Cmd
	service Service
}

type (
	companiesLoaded struct {
		companies []app.Company
		status    string
	}
	pageLoaded struct {
		text   string
		lean   float64
		status string
	}
	changed struct{ status string } // the list of companies is out of date
	failed  struct{ err error }
)

func newJobs(ctx context.Context, s Service) jobs {
	run := func(job func(context.Context) (tea.Msg, error)) tea.Cmd {
		return func() tea.Msg {
			msg, err := job(ctx)
			if err != nil {
				return failed{err}
			}
			return msg
		}
	}
	return jobs{run, s}
}

func (j jobs) companies(status string) tea.Cmd {
	return j.run(func(ctx context.Context) (tea.Msg, error) {
		all, err := j.service.Companies(ctx)
		return companiesLoaded{all, status}, err
	})
}

func (j jobs) follow(ticker, cik string) tea.Cmd {
	return j.run(func(ctx context.Context) (tea.Msg, error) {
		c, err := j.service.Follow(ctx, ticker, cik)
		return changed{"Following " + c.Name + ". Press u to fetch its data."}, err
	})
}

func (j jobs) refresh() tea.Cmd {
	return j.run(func(ctx context.Context) (tea.Msg, error) {
		done, err := j.service.Refresh(ctx)
		if err != nil && len(done) > 0 { // every source failed; the page says how
			return pageLoaded{text: present.Refreshed(done), status: "Problem: nothing could be refreshed"}, nil
		}
		return pageLoaded{text: present.Refreshed(done)}, err
	})
}

func (j jobs) analyse(ticker string) tea.Cmd {
	return j.run(func(ctx context.Context) (tea.Msg, error) {
		a, err := j.service.Analyse(ctx, ticker)
		return pageLoaded{text: present.Analysis(a), lean: a.Lean.Supported}, err
	})
}

func (j jobs) compare() tea.Cmd {
	return j.run(func(ctx context.Context) (tea.Msg, error) {
		c, err := j.service.Compare(ctx)
		return pageLoaded{text: present.Comparison(c)}, err
	})
}

func (j jobs) evidence() tea.Cmd {
	return j.run(func(context.Context) (tea.Msg, error) {
		return pageLoaded{text: present.Evidence(j.service.Evidence())}, nil
	})
}

func (j jobs) review() tea.Cmd {
	return j.run(func(ctx context.Context) (tea.Msg, error) {
		r, err := j.service.Review(ctx)
		return pageLoaded{text: present.Review(r)}, err
	})
}
