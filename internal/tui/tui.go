// Package tui is the terminal user interface, built on Bubble Tea. Tabs separate the
// user's stocks, a catalog to add more from, past forecasts, evidence and data. A key press opens
// the selected item, such as one stock's whole analysis.
package tui

import (
	"context"
	"slices"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/outline"
)

// Model is the state of the interface.
type Model struct {
	jobs    jobs
	agents  agents
	leaving bool // q was pressed while an agent runs
	every   Every
	state   outline.State
	outline outline.Outline
	tabs    tabs
	details viewport.Model
	reading bool // the details show instead of the tab's items
	asking  question
	about   string // the company whose file is asked for
	input   textinput.Model
	busy    spinner.Model
	work    []task          // the first is running, the others wait for it
	meter   meter           // how far the first has come
	begun   map[string]bool // what this program tried to update since the last retry
	ended   int             // how much work has finished
	marks   domain.Changes
	status  string // the last outcome or problem
	found   string // what agents stored last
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
	updates  string   // the stock or market that it brings up to date, if any
	auto     bool     // nobody asked for it, so what the user asks for goes first
}

// Every says how often to do what needs no key press. Zero means never.
type Every struct {
	Look  time.Duration // look for results that agents stored
	Retry time.Duration // try again what could not be updated
}

// New returns the interface. Ending the context ends any work that is running. While
// it is open, it brings each stock up to date once a day. The researcher starts agents.
func New(ctx context.Context, s Service, r Researcher, every Every) Model {
	m := Model{
		jobs: jobs{ctx, s, &tracker{}}, agents: agents{ctx: ctx, researcher: r}, every: every, details: viewport.New(), input: textinput.New(),
		busy: spinner.New(spinner.WithSpinner(spinner.Dot)), width: 80, height: 24,
	}
	m.work = []task{{doing: "Opening", job: m.jobs.open()}}
	return m.arrange()
}

// Init loads what is stored.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.work[0].job, m.busy.Tick, m.lookLater(), m.retryLater())
}

// lookDue says that it is time to look for new results.
type lookDue struct{}

func (m Model) lookLater() tea.Cmd { return after(m.every.Look, lookDue{}) }

// retryDue says that it is time to try again what could not be updated.
type retryDue struct{}

func (m Model) retryLater() tea.Cmd { return after(m.every.Retry, retryDue{}) }

func after(d time.Duration, msg tea.Msg) tea.Cmd {
	if d == 0 {
		return nil
	}
	return tea.Tick(d, func(time.Time) tea.Msg { return msg })
}

// Update handles a key, a new size or the outcome of work.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	if steps := next.jobs.track.snapshot(); !slices.Equal(steps, next.meter.steps) {
		next.meter.steps = steps
		next = next.arrange()
	}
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
		if len(m.work) == 0 && len(m.agents.stops) == 0 {
			return m, nil
		}
		var cmd tea.Cmd
		m.busy, cmd = m.busy.Update(msg)
		m.meter = m.meter.advance()
		m.tabs = m.tabs.with(m.tabs.tree().Animate())
		return m, cmd
	case lookDue:
		return m, m.jobs.look(m.marks, m.ended)
	case looked:
		if msg.after == m.ended { // otherwise it may be older than what is shown
			m = m.show(msg.news)
		}
		m, cmd := m.update()
		return m, tea.Batch(m.lookLater(), cmd)
	case agentMoved:
		if m.state.Agents[msg.ticker].Doing != stopping {
			m = m.note(msg.ticker, outline.Agent{Doing: msg.doing})
		}
		return m, msg.next
	case agentEnded:
		return m.finishAgent(msg), nil
	case retryDue:
		m.begun = nil
		m, cmd := m.update()
		return m, tea.Batch(m.retryLater(), cmd)
	case finished:
		return m.finish(msg)
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg) // the cursor's blinking
	return m, cmd
}

// finish shows the outcome of work, and starts what follows from it or waits its turn.
func (m Model) finish(msg finished) (Model, tea.Cmd) {
	ended := m.work[0]
	m.work, m.hint = m.work[1:], ""
	m = m.tried(ended.updates)
	if msg.retry {
		m.begun = nil
	}
	m.ended++
	if msg.status != "" && !ended.auto {
		m.status = msg.status
	}
	if msg.err != nil {
		if !ended.auto {
			m.status = "Problem: " + msg.err.Error()
		}
		m.state.Problem = msg.err.Error()
	}
	before := m.marks.Inputs
	m = m.show(msg.news)
	if m.ended == 1 { // opened
		m.tabs = m.tabs.reveal(m.state.Start())
	}
	var preview []string
	if m.marks.Inputs != before { // by this work, or by an agent meanwhile
		preview = slices.DeleteFunc(tickers(m.state.Companies), func(t string) bool { return slices.Contains(msg.keep, t) })
	}
	if about := slices.Concat(msg.keep, preview); len(about) > 0 {
		m.work = slices.Concat([]task{{doing: "Predicting", job: m.jobs.predict(msg.keep, preview), subjects: about}}, m.work)
	} else { // the bars stay while a prediction follows
		m.jobs.track.clear()
		m.meter = meter{}
	}
	return m.queueDue().next()
}

// update starts what is due, unless other work is running, which it then waits for.
func (m Model) update() (Model, tea.Cmd) {
	idle := len(m.work) == 0
	m = m.queueDue()
	if idle && len(m.work) > 0 {
		return m.next()
	}
	return m.arrange(), nil
}

// queueDue asks once for each stock that is out of date, also those an agent followed, so
// that one that cannot be updated is not tried all the time. The US market follows them.
func (m Model) queueDue() Model {
	due := make([]task, 0, len(m.state.Status.Due)+1)
	for _, ticker := range m.state.Status.Due {
		due = append(due, m.analysis(ticker))
	}
	if len(m.state.Companies) > 0 {
		due = append(due, m.market())
	}
	for _, t := range due {
		asked := slices.ContainsFunc(m.work, func(other task) bool { return other.updates == t.updates })
		if !asked && !m.begun[t.updates] {
			t.auto = true
			m = m.queue(t).tried(t.updates)
		}
	}
	return m
}

func (m Model) tried(subject string) Model {
	m.begun = copied(m.begun)
	m.begun[subject] = true
	return m
}

func (m Model) market() task {
	return task{doing: "Calculating for the US market", job: m.jobs.market(), subjects: []string{app.USMarket}, updates: app.USMarket}
}

func (m Model) analysis(ticker string) task {
	return task{doing: "Analysing " + ticker, job: m.jobs.analyse(ticker), subjects: []string{ticker}, updates: ticker}
}

// show applies what was read to what is known, and says what agents have added.
func (m Model) show(n news) Model {
	before, opening := m.state, m.marks == (domain.Changes{})
	if n.change != nil {
		m.state, m.marks = n.change(m.state), n.marks
	}
	if found := m.state.FoundSince(before); found != "" && !opening {
		m.found = found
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
	m.state.Downloads = map[string]app.Progress{}
	for _, s := range m.meter.steps {
		if s.phase == download {
			m.state.Downloads[s.name] = s.state
		}
	}
	m.outline = outline.Build(m.state)
	m.tabs = m.tabs.set(m.outline.Views())
	return m.fit()
}

// start runs work once all that was asked for before it has finished. Meanwhile the user can
// look around and ask for more.
func (m Model) start(t task) (Model, tea.Cmd) {
	before := len(m.work)
	m = m.queue(t)
	switch {
	case len(m.work) == before:
		m.hint = "Already asked for"
		return m, nil
	case before > 0:
		return m.arrange(), nil
	}
	return m.next()
}

// queue adds work unless the same is there already. What the user asks for goes before what
// nobody asked for, but not before the first, which is running.
func (m Model) queue(t task) Model {
	if slices.ContainsFunc(m.work, func(other task) bool { return other.doing == t.doing }) {
		return m
	}
	at := len(m.work)
	if i := slices.IndexFunc(m.work, func(other task) bool { return other.auto }); i >= 0 && !t.auto {
		at = max(i, 1)
	}
	m.work = slices.Insert(slices.Clone(m.work), at, t) // a copy, because earlier models share it
	return m
}

// next runs the first task, if there is one.
func (m Model) next() (Model, tea.Cmd) {
	m = m.arrange()
	if len(m.work) == 0 {
		return m, nil
	}
	return m, tea.Batch(m.work[0].job, m.busy.Tick)
}

// turnTo changes the tabs, and shows the details of a newly selected item from their start.
func (m Model) turnTo(t tabs) Model {
	if !slices.Equal(t.selected(), m.tabs.selected()) {
		m.details.GotoTop()
	}
	m.tabs = t
	return m
}
