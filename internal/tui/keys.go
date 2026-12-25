package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/outline"
)

// question is what the user is typing an answer to.
type question int

const (
	nothing question = iota
	whichCompany
	whichFile
	whichItem
	whetherToStart
)

func (m Model) press(key tea.KeyPressMsg) (Model, tea.Cmd) {
	if key.String() == "ctrl+c" {
		return m, tea.Quit
	}
	m.hint = ""
	if m.asking != nothing {
		return m.pressAnswering(key)
	}
	m.status = ""
	switch key.String() {
	case "q":
		return m, tea.Quit
	case "a":
		return m.follow()
	case "u":
		return m.start("Updating all data", m.jobs.refresh(), outline.Data)
	case "i":
		return m.askForFile()
	case "r":
		return m.run()
	case "g":
		m.reading = false
		return m.sel(m.tree.Reveal(outline.AgentsFor(m.tree.Selected()))), nil
	case "/":
		return m.ask(whichItem, "Find: ", "value")
	case "n":
		return m.find(m.sought), nil
	}
	if m.reading {
		return m.pressReading(key)
	}
	return m.pressBrowsing(key), nil
}

func (m Model) pressBrowsing(key tea.KeyPressMsg) Model {
	switch key.String() {
	case "up", "k":
		return m.sel(m.tree.Move(-1))
	case "down", "j":
		return m.sel(m.tree.Move(1))
	case "pgup":
		return m.sel(m.tree.Move(-10))
	case "pgdown":
		return m.sel(m.tree.Move(10))
	case "left", "h", "esc":
		return m.sel(m.tree.Out())
	case "tab":
		m.reading = true
	case "enter", "right", "l":
		next, isBranch := m.tree.Toggle()
		m.tree, m.reading = next, !isBranch
	}
	return m
}

func (m Model) pressReading(key tea.KeyPressMsg) (Model, tea.Cmd) {
	switch key.String() {
	case "esc", "tab", "left", "h", "enter":
		m.reading = false
		return m, nil
	}
	var cmd tea.Cmd
	m.details, cmd = m.details.Update(key)
	return m, cmd
}

// ask puts a question on the status line.
func (m Model) ask(q question, prompt, example string) (Model, tea.Cmd) {
	m.asking = q
	m.input.Reset()
	m.input.Prompt, m.input.Placeholder = prompt, example
	return m, m.input.Focus()
}

// follow follows the company selected in the list to choose from. Anywhere else it asks which.
func (m Model) follow() (Model, tea.Cmd) {
	c, ok := m.state.Candidate(m.tree.Selected())
	if !ok {
		return m.ask(whichCompany, "Ticker and SEC number: ", "AAPL 320193")
	}
	if m.state.Follows(c.Ticker) {
		m.hint = "You already follow " + c.Name
		return m, nil
	}
	return m.start("Following "+c.Ticker, m.jobs.follow(c.Ticker, c.CIK))
}

func (m Model) askForFile() (Model, tea.Cmd) {
	subject, ok := outline.Subject(m.tree.Selected())
	if !ok || subject == outline.Market {
		m.hint = "Choose a company first"
		return m, nil
	}
	m.about = subject
	return m.ask(whichFile, "CSV file with prices of "+subject+": ", "~/prices.csv")
}

func (m Model) pressAnswering(key tea.KeyPressMsg) (Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		return m.stopAsking(), nil
	case "enter":
		if m.asking == whetherToStart {
			return m.startAgent()
		}
		return m.answer(strings.TrimSpace(m.input.Value()))
	}
	if m.asking == whetherToStart {
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(key)
	return m, cmd
}

func (m Model) stopAsking() Model {
	m.asking = nothing
	m.input.Blur()
	return m
}

// answer acts on what was typed. An answer that cannot be used now stays, to be corrected
// or tried again.
func (m Model) answer(text string) (Model, tea.Cmd) {
	words := strings.Fields(text)
	switch {
	case text == "":
		return m.stopAsking(), nil
	case m.asking == whichItem:
		return m.stopAsking().find(text), nil
	case m.doing != "":
		m.hint = "Wait until this has finished"
		return m, nil
	case m.asking == whichFile:
		return m.stopAsking().start("Importing prices", m.jobs.importPrices(m.about, text), m.about)
	case len(words) > 2:
		m.hint = "Type a ticker, then the company's SEC number (CIK)"
		return m, nil
	default:
		return m.stopAsking().start("Following "+words[0], m.jobs.follow(words[0], strings.Join(words[1:], "")))
	}
}

// run works out what the selected item is about: one calculation, or all of them, and a new
// forecast if it is a company. For a job of an agent it asks before starting it.
func (m Model) run() (Model, tea.Cmd) {
	path := m.tree.Selected()
	if job, ok := outline.AgentJob(path); ok {
		return m.offerAgent(job), nil
	}
	if outline.AmongAgents(path) { // r must not run the company's calculations instead
		m.hint = "Choose an agent and one of its jobs first"
		return m, nil
	}
	subject, ok := outline.Subject(path)
	if !ok {
		m.hint = "Choose a company, the US market or one of their calculations first"
		return m, nil
	}
	var kinds []string
	if kind, ok := outline.Kind(path); ok {
		kinds = []string{kind}
	}
	forecast := len(kinds) == 0 && subject != outline.Market
	return m.start("Calculating for "+subject, m.jobs.calculate(subject, forecast, kinds...), subject)
}

func (m Model) find(text string) Model {
	path, ok := m.outline.Find(m.tree.Selected(), text)
	if !ok {
		m.hint = "Nothing found"
		return m
	}
	m.sought, m.reading = text, false
	return m.sel(m.tree.Reveal(path))
}
