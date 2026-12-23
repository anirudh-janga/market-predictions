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
)

func (m Model) press(key tea.KeyPressMsg) (Model, tea.Cmd) {
	if key.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if m.asking != nothing {
		return m.pressAnswering(key)
	}
	m.status = ""
	switch key.String() {
	case "q":
		return m, tea.Quit
	case "a":
		return m.ask(whichCompany, "Ticker and SEC number: ", "AAPL 320193")
	case "u":
		return m.start("Updating all data", m.jobs.refresh(), outline.Data)
	case "i":
		return m.askForFile()
	case "r":
		return m.run()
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

func (m Model) askForFile() (Model, tea.Cmd) {
	subject, ok := outline.Subject(m.tree.Selected())
	if !ok || subject == outline.Market {
		m.status = "Choose a company first"
		return m, nil
	}
	return m.ask(whichFile, "CSV file with prices of "+subject+": ", "~/prices.csv")
}

func (m Model) pressAnswering(key tea.KeyPressMsg) (Model, tea.Cmd) {
	switch key.String() {
	case "esc":
		return m.stopAsking(), nil
	case "enter":
		return m.answer(strings.TrimSpace(m.input.Value()))
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(key)
	return m, cmd
}

func (m Model) stopAsking() Model {
	m.asking, m.status = nothing, ""
	m.input.Blur()
	return m
}

func (m Model) answer(text string) (Model, tea.Cmd) {
	asked := m.asking
	m = m.stopAsking()
	if text == "" {
		return m, nil
	}
	switch asked {
	case whichItem:
		return m.find(text), nil
	case whichFile:
		subject, _ := outline.Subject(m.tree.Selected())
		return m.start("Importing prices", m.jobs.importPrices(subject, text), subject)
	default:
		words := strings.Fields(text)
		if len(words) > 2 {
			m.status = "Type a ticker, then the company's SEC number (CIK)"
			return m, nil
		}
		return m.start("Following "+words[0], m.jobs.follow(words[0], strings.Join(words[1:], "")))
	}
}

// run calculates what the selected item is about: one calculation, or all for a company or
// the market.
func (m Model) run() (Model, tea.Cmd) {
	path := m.tree.Selected()
	subject, ok := outline.Subject(path)
	if !ok {
		m.status = "Choose a company, the US market or one of their calculations first"
		return m, nil
	}
	var kinds []string
	if kind, ok := outline.Kind(path); ok {
		kinds = []string{kind}
	}
	return m.start("Calculating for "+subject, m.jobs.calculate(subject, kinds...), subject)
}

func (m Model) find(text string) Model {
	path, ok := m.outline.Find(m.tree.Selected(), text)
	if !ok {
		m.status = "Nothing found"
		return m
	}
	m.sought, m.reading = text, false
	return m.sel(m.tree.Reveal(path))
}
