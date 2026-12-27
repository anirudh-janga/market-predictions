package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/app"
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
	m.hint = ""
	if m.asking != nothing {
		return m.pressAnswering(key)
	}
	m.status = ""
	switch key.String() {
	case "q":
		return m, tea.Quit
	case "a":
		return m.add()
	case "x":
		return m.remove()
	case "i":
		return m.askForFile()
	case "r":
		return m.analyse()
	case "/":
		return m.ask(whichItem, "Find: ", "value")
	case "n":
		return m.find(m.sought), nil
	}
	if m.reading {
		return m.pressReading(key)
	}
	if key.String() == "enter" {
		return m.enter()
	}
	return m.pressBrowsing(key), nil
}

// enter adds the selected company of the catalog, or opens the page of a stock that was
// added. Elsewhere it opens a branch, or shows the details of a leaf.
func (m Model) enter() (Model, tea.Cmd) {
	if _, ok := m.state.Candidate(m.tree.Selected()); !ok {
		next, isBranch := m.tree.Toggle()
		m.tree, m.reading = next, !isBranch
		return m, nil
	}
	ticker, added := m.state.Subject(m.tree.Selected())
	if !added {
		return m.add()
	}
	m = m.sel(m.tree.Reveal(outline.Stock(ticker)))
	m.reading = true
	return m, nil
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
	case "right", "l":
		m.tree, _ = m.tree.Toggle()
	}
	return m
}

func (m Model) pressReading(key tea.KeyPressMsg) (Model, tea.Cmd) {
	switch key.String() {
	case "esc", "left", "h", "enter":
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

// add adds the company selected in the catalog and analyses it. Anywhere else it asks which.
func (m Model) add() (Model, tea.Cmd) {
	c, ok := m.state.Candidate(m.tree.Selected())
	if !ok {
		return m.ask(whichCompany, "Ticker and SEC number: ", "AAPL 320193")
	}
	if m.state.Has(c.Ticker) {
		m.hint = "You already added " + c.Name
		return m, nil
	}
	return m.addCompany(c.Ticker, c.CIK)
}

func (m Model) addCompany(ticker, cik string) (Model, tea.Cmd) {
	return m.start(task{"Adding and analysing " + ticker, m.jobs.add(ticker, cik), []string{ticker}})
}

func (m Model) remove() (Model, tea.Cmd) {
	subject, ok := m.state.Subject(m.tree.Selected())
	if !ok {
		m.hint = "Choose one of your stocks first"
		return m, nil
	}
	m.reading = false
	return m.start(task{"Removing " + subject, m.jobs.remove(subject), nil})
}

func (m Model) askForFile() (Model, tea.Cmd) {
	subject, ok := m.state.Subject(m.tree.Selected())
	if !ok {
		m.hint = "Choose one of your stocks first"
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
		return m.answer(strings.TrimSpace(m.input.Value()))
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

// answer acts on what was typed. An answer that cannot be used stays, to be corrected.
func (m Model) answer(text string) (Model, tea.Cmd) {
	words := strings.Fields(text)
	switch {
	case text == "":
		return m.stopAsking(), nil
	case m.asking == whichItem:
		return m.stopAsking().find(text), nil
	case m.asking == whichFile:
		return m.stopAsking().start(task{"Importing prices of " + m.about, m.jobs.importPrices(m.about, text), []string{m.about}})
	case len(words) > 2:
		m.hint = "Type a ticker, then the company's SEC number (CIK)"
		return m, nil
	}
	ticker, cik := strings.ToUpper(words[0]), strings.Join(words[1:], "")
	if c, ok := m.state.Listed(ticker); ok && cik == "" {
		cik = c.CIK
	}
	return m.stopAsking().addCompany(ticker, cik)
}

// analyse downloads what is new and analyses the selected stock or, elsewhere, all of them.
func (m Model) analyse() (Model, tea.Cmd) {
	path := m.tree.Selected()
	if subject, ok := m.state.Subject(path); ok {
		return m.start(task{"Analysing " + subject, m.jobs.analyse(subject), []string{subject}})
	}
	if c, ok := m.state.Candidate(path); ok {
		m.hint = "Press enter to add " + c.Name + " first"
		return m, nil
	}
	all := tickers(m.state.Companies)
	return m.start(task{"Analysing everything", m.jobs.analyseAll(all), slices.Concat(all, []string{outline.Data, app.USMarket})})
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
