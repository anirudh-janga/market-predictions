// Package tui is the terminal user interface, built on Bubble Tea.
package tui

import (
	"context"
	"strings"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

// Service is what the interface needs.
type Service interface {
	Follow(ctx context.Context, ticker, cik string) (app.Company, error)
	Companies(ctx context.Context) ([]app.Company, error)
	Refresh(ctx context.Context) ([]app.Refreshed, error)
	Analyse(ctx context.Context, ticker string) (app.Analysis, error)
	Compare(ctx context.Context, tickers ...string) (app.Comparison, error)
	Evidence() app.Evidence
	Review(ctx context.Context) (app.Review, error)
}

// mode is what the keys do at the moment.
type mode int

const (
	choosing mode = iota // the list of companies
	reading              // a page of text
	typing               // the company to follow
	working              // waiting for a use case; keys other than quit are ignored
)

// Model is the state of the interface.
type Model struct {
	jobs      jobs
	mode      mode
	before    mode // the mode to go back to from working or typing
	companies []app.Company
	selected  int
	text      string // the page before it is fitted to the width
	page      viewport.Model
	input     textinput.Model
	busy      spinner.Model
	doing     string // what is being waited for
	status    string // the last outcome or problem
	width     int
	height    int
}

// New returns the interface. Ending the context ends any use case that is running.
func New(ctx context.Context, s Service) Model {
	input := textinput.New()
	input.Prompt = "Ticker and SEC number: "
	input.Placeholder = "AAPL 320193"
	page := viewport.New()
	m := Model{
		jobs: newJobs(ctx, s), mode: working, doing: "Opening",
		page: page, input: input, busy: spinner.New(spinner.WithSpinner(spinner.Dot)),
	}
	return m.resize(80, 24)
}

// Init loads the companies.
func (m Model) Init() tea.Cmd {
	return tea.Batch(m.jobs.companies(""), m.busy.Tick)
}

// Update handles a key, a new size or the outcome of a use case.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		return m.resize(msg.Width, msg.Height), nil
	case tea.KeyPressMsg:
		return m.press(msg)
	case spinner.TickMsg:
		return m.tick(msg)
	case companiesLoaded:
		return m.showCompanies(msg), nil
	case pageLoaded:
		return m.showPage(msg), nil
	case changed:
		return m, m.jobs.companies(msg.status)
	case failed:
		m.mode, m.status = m.before, "Problem: "+msg.err.Error()
		return m, nil
	}
	return m.forward(msg)
}

// headerLines and footerLines are the rows that View uses around the page.
const (
	headerLines = 4
	footerLines = 3
)

func (m Model) resize(width, height int) Model {
	m.width, m.height = width, height
	m.page.SetWidth(width)
	m.page.SetHeight(max(height-headerLines-footerLines, 1))
	m.page.SetContent(ansi.Wrap(m.text, max(width, 1), ""))
	m.input.SetWidth(max(width-len(m.input.Prompt)-1, 1))
	return m
}

func (m Model) tick(msg spinner.TickMsg) (tea.Model, tea.Cmd) {
	if m.mode != working {
		return m, nil
	}
	var cmd tea.Cmd
	m.busy, cmd = m.busy.Update(msg)
	return m, cmd
}

func (m Model) showCompanies(msg companiesLoaded) Model {
	m.companies = msg.companies
	m.selected = min(m.selected, max(len(m.companies)-1, 0))
	m.mode, m.status = choosing, msg.status
	return m
}

func (m Model) showPage(msg pageLoaded) Model {
	m.mode, m.status = reading, ""
	m.text = paint(strings.TrimPrefix(msg.text, app.Notice+"\n\n"), msg.lean)
	m.page.GotoTop()
	return m.resize(m.width, m.height)
}

func (m Model) press(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.String() == "ctrl+c" || key.String() == "q" && m.mode != typing {
		return m, tea.Quit
	}
	switch m.mode {
	case working:
		return m, nil
	case typing:
		return m.pressTyping(key)
	default:
		return m.pressBrowsing(key)
	}
}

func (m Model) pressTyping(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		m.input.Blur()
		m.mode = choosing
		return m, nil
	case "enter":
		words := strings.Fields(m.input.Value())
		if len(words) == 0 || len(words) > 2 {
			m.status = "Type a ticker, then the company's SEC number (CIK)"
			return m, nil
		}
		m.input.Blur()
		return m.start("Following "+words[0], m.jobs.follow(words[0], strings.Join(words[1:], "")))
	}
	return m.forward(key)
}

func (m Model) pressBrowsing(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "a":
		m.mode, m.status = typing, ""
		m.input.Reset()
		return m, m.input.Focus()
	case "u":
		return m.start("Updating all data", m.jobs.refresh())
	case "c":
		return m.start("Comparing", m.jobs.compare())
	case "e":
		return m.start("Opening the evidence", m.jobs.evidence())
	case "p":
		return m.start("Reviewing past forecasts", m.jobs.review())
	case "esc":
		m.mode, m.status = choosing, ""
		return m, nil
	}
	if m.mode == reading {
		return m.forward(key)
	}
	return m.pressChoosing(key)
}

func (m Model) pressChoosing(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "up", "k":
		m.selected = max(m.selected-1, 0)
	case "down", "j":
		m.selected = min(m.selected+1, max(len(m.companies)-1, 0))
	case "enter":
		if len(m.companies) == 0 {
			return m, nil
		}
		ticker := m.companies[m.selected].Ticker
		return m.start("Analysing "+ticker, m.jobs.analyse(ticker))
	}
	return m, nil
}

// start shows that a use case is running until its outcome arrives.
func (m Model) start(doing string, job tea.Cmd) (tea.Model, tea.Cmd) {
	m.before, m.mode, m.doing, m.status = m.mode, working, doing, ""
	if m.before == typing {
		m.before = choosing
	}
	return m, tea.Batch(job, m.busy.Tick)
}

// forward passes a message on to the part of the screen in use.
func (m Model) forward(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.mode {
	case typing:
		m.input, cmd = m.input.Update(msg)
	case reading:
		m.page, cmd = m.page.Update(msg)
	}
	return m, cmd
}
