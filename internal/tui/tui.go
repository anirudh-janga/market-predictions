// Package tui is the terminal user interface, built on Bubble Tea. One screen shows the
// user's stocks and a catalog to add more from or, on a key press, one stock's whole analysis.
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
	reading bool // the details show instead of the tree
	asking  question
	about   string // the company whose file is asked for
	input   textinput.Model
	busy    spinner.Model
	work    []task // the first is running, the others wait for it
	ended   int    // how much work has finished
	marks   domain.Changes
	status  string // the last outcome or problem
	hint    string // why the last key did nothing
	sought  string
	width   int
	height  int
}

// task is work that runs in the background.
type task struct {
	doing    string // tells the user, and tells tasks apart
	job      tea.Cmd
	subjects []string // the tickers and so on that it is about
}

// New returns the interface. Ending the context ends any work that is running. The
// interval is how often to look for results that agents stored; zero means never.
func New(ctx context.Context, s Service, every time.Duration) Model {
	m := Model{
		jobs: jobs{ctx, s}, every: every, details: viewport.New(), input: textinput.New(),
		busy: spinner.New(spinner.WithSpinner(spinner.Dot)), width: 80, height: 24,
	}
	m.work = []task{{doing: "Opening", job: m.jobs.open()}}
	return m.arrange()
}

// Init loads what is stored.
func (m Model) Init() tea.Cmd { return tea.Batch(m.work[0].job, m.busy.Tick, m.lookLater()) }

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
		if len(m.work) == 0 {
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

// finish shows the outcome of work, and starts what follows from it or waits its turn.
func (m Model) finish(msg finished) (Model, tea.Cmd) {
	m.work, m.hint = m.work[1:], ""
	m.ended++
	if msg.status != "" {
		m.status = msg.status
	}
	if msg.err != nil {
		m.status = "Problem: " + msg.err.Error()
		m.state.Problem = msg.err.Error()
	}
	before := m.marks.Inputs
	m = m.show(msg.news)
	if m.ended == 1 { // opened
		m.tree = m.tree.Reveal(outline.Stock("")).Reveal(m.state.Start())
	}
	var preview []string
	if m.marks.Inputs != before { // by this work, or by an agent meanwhile
		preview = slices.DeleteFunc(tickers(m.state.Companies), func(t string) bool { return slices.Contains(msg.keep, t) })
	}
	if about := slices.Concat(msg.keep, preview); len(about) > 0 {
		m.work = slices.Concat([]task{{"Predicting", m.jobs.predict(msg.keep, preview), about}}, m.work)
	}
	return m.next()
}

// show applies what was read to what is known.
func (m Model) show(n news) Model {
	if n.change != nil {
		m.state, m.marks = n.change(m.state), n.marks
	}
	return m.arrange()
}

func (m Model) arrange() Model {
	m.state.Busy = map[string]bool{}
	for _, t := range m.work {
		for _, subject := range t.subjects {
			m.state.Busy[subject] = true
		}
	}
	m.outline = outline.Build(m.state)
	m.tree = m.tree.SetNodes(m.outline.Nodes()...)
	return m.fit()
}

// start runs work once all that was asked for before it has finished. Meanwhile the user can
// look around and ask for more.
func (m Model) start(t task) (Model, tea.Cmd) {
	if slices.ContainsFunc(m.work, func(other task) bool { return other.doing == t.doing }) {
		m.hint = "Already asked for"
		return m, nil
	}
	m.work = slices.Concat(m.work, []task{t}) // a copy, because earlier models share it
	if len(m.work) > 1 {
		return m.arrange(), nil
	}
	return m.next()
}

// next runs the first task, if there is one.
func (m Model) next() (Model, tea.Cmd) {
	m = m.arrange()
	if len(m.work) == 0 {
		return m, nil
	}
	return m, tea.Batch(m.work[0].job, m.busy.Tick)
}

// sel changes the tree, and shows the details of a newly selected item from their start.
func (m Model) sel(t tree.Model) Model {
	if !slices.Equal(t.Selected(), m.tree.Selected()) {
		m.details.GotoTop()
	}
	m.tree = t
	return m
}
