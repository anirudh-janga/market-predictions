// Package tui is the terminal user interface, built on Bubble Tea. One screen shows a tree
// of everything the program knows, and the details of the selected item.
package tui

import (
	"context"
	"slices"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/outline"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// Model is the state of the interface.
type Model struct {
	jobs    jobs
	every   time.Duration // how often to look for what others stored
	state   outline.State
	outline outline.Outline
	tree    tree.Model
	details viewport.Model
	reading bool // the arrow keys scroll the details
	asking  question
	about   string // the company whose file is asked for
	input   textinput.Model
	busy    spinner.Model
	doing   string // what is being waited for; empty if nothing
	ended   int    // how much work has finished
	marks   domain.Changes
	status  string // the last outcome or problem
	hint    string // why the last key did nothing
	sought  string
	width   int
	height  int
}

// New returns the interface. Ending the context ends any work that is running. The
// interval is how often to look for results that agents stored; zero means never.
func New(ctx context.Context, s Service, every time.Duration) Model {
	m := Model{
		jobs: jobs{ctx, s}, every: every, details: viewport.New(), input: textinput.New(),
		busy: spinner.New(spinner.WithSpinner(spinner.Dot)), width: 80, height: 24,
	}
	m.doing = "Opening"
	return m.arrange()
}

// Init loads what is stored.
func (m Model) Init() tea.Cmd { return tea.Batch(m.jobs.open(), m.busy.Tick, m.lookLater()) }

// lookDue says that it is time to look for new results.
type lookDue struct{}

func (m Model) lookLater() tea.Cmd {
	if m.every == 0 {
		return nil
	}
	return tea.Tick(m.every, func(time.Time) tea.Msg { return lookDue{} })
}

// Update handles a key, a new size or the outcome of work.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	return next.fit(), cmd
}

func (m Model) handle(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = max(msg.Width, 1), max(msg.Height, 1)
		return m, nil
	case tea.KeyPressMsg:
		return m.press(msg)
	case spinner.TickMsg:
		if m.doing == "" {
			return m, nil
		}
		var cmd tea.Cmd
		m.busy, cmd = m.busy.Update(msg)
		return m, cmd
	case lookDue:
		return m, m.jobs.look(m.marks, m.ended)
	case looked:
		if msg.after == m.ended { // otherwise it may be older than what is shown
			m = m.show(msg.news)
		}
		return m, m.lookLater()
	case finished:
		return m.finish(msg)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg) // the cursor's blinking
	return m, cmd
}

// finish shows the outcome of work, and starts what follows from it.
func (m Model) finish(msg finished) (Model, tea.Cmd) {
	m.doing, m.hint, m.state.Busy = "", "", nil
	m.ended++
	if msg.status != "" {
		m.status = msg.status
	}
	if msg.err != nil {
		m.status = "Problem: " + msg.err.Error()
		m.state.Problem = msg.err.Error()
	}
	m = m.show(msg.news)
	if msg.then == nil {
		return m, nil
	}
	return msg.then(m)
}

// preview shows forecasts without keeping them. The first forecast of a day is final, and
// the data may be about to be updated.
func (m Model) preview() (Model, tea.Cmd) { return m.analyse(m.jobs.service.Preview) }

// keep works out forecasts of the companies, or of all, and keeps them for review.
func (m Model) keep(only ...string) (Model, tea.Cmd) {
	return m.analyse(m.jobs.service.Compare, only...)
}

func (m Model) analyse(run forecaster, only ...string) (Model, tea.Cmd) {
	if len(m.state.Companies) == 0 {
		return m, nil
	}
	busy := only
	if len(busy) == 0 {
		busy = tickers(m.state.Companies)
	}
	return m.start("Analysing", m.jobs.analyse(run, only...), busy...)
}

// show applies what was read to what is known.
func (m Model) show(n news) Model {
	if n.change != nil {
		m.state, m.marks = n.change(m.state), n.marks
	}
	return m.arrange()
}

func (m Model) arrange() Model {
	m.outline = outline.Build(m.state)
	m.tree = m.tree.SetNodes(m.outline.Nodes()...)
	return m.fit()
}

// start shows that work is running until its outcome arrives. One piece runs at a time;
// meanwhile the user can look around.
func (m Model) start(doing string, job tea.Cmd, subjects ...string) (Model, tea.Cmd) {
	if m.doing != "" {
		m.hint = "Wait until this has finished"
		return m, nil
	}
	m.doing, m.state.Busy = doing, map[string]bool{}
	for _, s := range subjects {
		m.state.Busy[s] = true
	}
	return m.arrange(), tea.Batch(job, m.busy.Tick)
}

// sel changes the tree, and shows the details of a newly selected item from their start.
func (m Model) sel(t tree.Model) Model {
	if !slices.Equal(t.Selected(), m.tree.Selected()) {
		m.details.GotoTop()
	}
	m.tree = t
	return m
}
