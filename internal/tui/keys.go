package tui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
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
	whichToken
)

func (m Model) press(key tea.KeyPressMsg) (Model, tea.Cmd) {
	if key.String() == "ctrl+c" {
		return m, tea.Quit
	}
	m.hint = ""
	if m.asking != nothing {
		return m.pressAnswering(key)
	}
	m.status, m.found = "", ""
	if key.String() == "q" {
		return m.quit()
	}
	m.leaving = false
	switch key.String() {
	case "g":
		return m.research()
	case "a":
		return m.add()
	case "x":
		return m.remove()
	case "i":
		return m.askForFile()
	case "t":
		return m.askForToken()
	case "r":
		return m.analyse()
	case "R":
		return m.analyseAll()
	case "tab":
		return m.leave(m.tabs.turn(1)), nil
	case "shift+tab":
		return m.leave(m.tabs.turn(-1)), nil
	case "1", "2", "3", "4", "5":
		return m.leave(m.tabs.turn(int(key.Code-'1') - m.tabs.current)), nil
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

// leave shows another tab, from its items.
func (m Model) leave(t tabs) Model {
	m.reading = false
	return m.turnTo(t)
}

// enter adds the selected company of the catalog, or opens the page of a stock that was
// added. Elsewhere it opens a branch, or shows the details of a leaf.
func (m Model) enter() (Model, tea.Cmd) {
	if _, ok := m.state.Candidate(m.tabs.selected()); !ok {
		if len(m.tabs.selected()) == 1 {
			return m, nil // the tab is empty
		}
		next, isBranch := m.tabs.tree().Toggle()
		m.tabs, m.reading = m.tabs.with(next), !isBranch
		return m, nil
	}
	ticker, added := m.state.Subject(m.tabs.selected())
	if !added {
		return m.add()
	}
	m = m.turnTo(m.tabs.reveal(outline.Stock(ticker)))
	m.reading = true
	return m, nil
}

func (m Model) pressBrowsing(key tea.KeyPressMsg) Model {
	switch key.String() {
	case "up", "k":
		return m.turnTo(m.tabs.with(m.tabs.tree().Move(-1)))
	case "down", "j":
		return m.turnTo(m.tabs.with(m.tabs.tree().Move(1)))
	case "pgup":
		return m.turnTo(m.tabs.with(m.tabs.tree().Move(-10)))
	case "pgdown":
		return m.turnTo(m.tabs.with(m.tabs.tree().Move(10)))
	case "left", "h", "esc":
		return m.turnTo(m.tabs.with(m.tabs.tree().Out()))
	case "right", "l":
		next, _ := m.tabs.tree().Toggle()
		m.tabs = m.tabs.with(next)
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
	m.input.Prompt, m.input.Placeholder, m.input.EchoMode = prompt, example, textinput.EchoNormal
	return m, m.input.Focus()
}

// add adds the company selected in the catalog and analyses it. Anywhere else it asks which.
func (m Model) add() (Model, tea.Cmd) {
	c, ok := m.state.Candidate(m.tabs.selected())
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
	return m.start(task{doing: "Adding and analysing " + ticker, job: m.jobs.add(ticker, cik), subjects: []string{ticker}, updates: ticker})
}

func (m Model) remove() (Model, tea.Cmd) {
	subject, ok := m.state.Subject(m.tabs.selected())
	if !ok {
		m.hint = "Choose one of your stocks first"
		return m, nil
	}
	m.reading = false
	m = m.stopAgent(subject)
	return m.start(task{doing: "Removing " + subject, job: m.jobs.remove(subject)})
}

func (m Model) askForFile() (Model, tea.Cmd) {
	subject, ok := m.state.Subject(m.tabs.selected())
	if !ok {
		m.hint = "Choose one of your stocks first"
		return m, nil
	}
	m.about = subject
	return m.ask(whichFile, "CSV file with prices of "+subject+": ", "~/prices.csv")
}

// askForToken hides what is typed, and says where to get a token if there is none.
func (m Model) askForToken() (Model, tea.Cmd) {
	m, cmd := m.ask(whichToken, "Token for prices: ", "paste it here")
	m.input.EchoMode = textinput.EchoPassword
	m.hint = m.state.Status.Needs
	return m, cmd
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
	case m.asking == whichToken:
		return m.stopAsking().start(task{doing: "Checking the token", job: m.jobs.setToken(text)})
	case m.asking == whichFile:
		return m.stopAsking().start(task{doing: "Importing prices of " + m.about, job: m.jobs.importPrices(m.about, text), subjects: []string{m.about}})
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

// analyse downloads what is new about the selected stock and analyses it.
func (m Model) analyse() (Model, tea.Cmd) {
	path := m.tabs.selected()
	if subject, ok := m.state.Subject(path); ok {
		return m.start(m.analysis(subject))
	}
	if c, ok := m.state.Candidate(path); ok {
		m.hint = "Press enter to add " + c.Name + " first"
		return m, nil
	}
	m.hint = "Choose one of your stocks first, or press R for all"
	return m, nil
}

// analyseAll analyses the stocks one after another, so that each result shows once it is there.
func (m Model) analyseAll() (Model, tea.Cmd) {
	if len(m.state.Companies) == 0 {
		m.hint = "Add a stock from the catalog first"
		return m, nil
	}
	idle := len(m.work) == 0
	for _, t := range tickers(m.state.Companies) {
		m = m.queue(m.analysis(t))
	}
	m = m.queue(m.market())
	if idle {
		return m.next()
	}
	return m.arrange(), nil
}

func (m Model) find(text string) Model {
	path, ok := m.outline.Find(m.tabs.selected(), text)
	if !ok {
		m.hint = "Nothing found"
		return m
	}
	m.sought, m.reading = text, false
	return m.turnTo(m.tabs.reveal(path))
}
