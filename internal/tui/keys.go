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
	whichItems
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
	case "?":
		m.allKeys = !m.allKeys
		return m, nil
	case "n":
		m.folded = !m.folded
		return m, nil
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
		return m.with(m.tabs.turn(1)), nil
	case "shift+tab":
		return m.with(m.tabs.turn(-1)), nil
	case "1", "2", "3", "4", "5":
		return m.with(m.tabs.turn(int(key.Code-'1') - m.tabs.current)), nil
	case "/":
		return m.startFilter()
	}
	if key.String() == "enter" {
		return m.enter()
	}
	return m.pressBrowsing(key), nil
}

// enter adds the selected company of the catalog, or goes to the stock if it was added.
// Elsewhere it opens or closes the item.
func (m Model) enter() (Model, tea.Cmd) {
	if _, ok := m.state.Candidate(m.tabs.selected()); !ok {
		return m.toggle(), nil
	}
	ticker, added := m.state.Subject(m.tabs.selected())
	if !added {
		return m.add()
	}
	stocks := m.tabs.reveal(outline.Stock(ticker))
	m.tabs = stocks.with(stocks.tree().Open())
	return m, nil
}

func (m Model) toggle() Model {
	next, _ := m.tabs.tree().Toggle()
	m.tabs = m.tabs.with(next)
	return m
}

func (m Model) pressBrowsing(key tea.KeyPressMsg) Model {
	switch key.String() {
	case "up", "k":
		return m.with(m.tabs.with(m.tabs.tree().Move(-1)))
	case "down", "j":
		return m.with(m.tabs.with(m.tabs.tree().Move(1)))
	case "pgup":
		return m.with(m.tabs.with(m.tabs.tree().Move(-10)))
	case "pgdown":
		return m.with(m.tabs.with(m.tabs.tree().Move(10)))
	case "esc":
		if m.tabs.filter() != "" {
			return m.with(m.tabs.filtered(""))
		}
		return m.with(m.tabs.with(m.tabs.tree().Out()))
	case "left", "h":
		return m.with(m.tabs.with(m.tabs.tree().Out()))
	case "right", "l":
		return m.toggle()
	}
	return m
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
		if m.asking == whichItems {
			m.tabs = m.tabs.filtered("")
		}
		return m.stopAsking(), nil
	case "enter":
		return m.answer(strings.TrimSpace(m.input.Value()))
	}
	return m.typed(key)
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
	case text == "", m.asking == whichItems: // which has been applied already
		return m.stopAsking(), nil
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

// startFilter lets the user type what the items of this tab must contain.
func (m Model) startFilter() (Model, tea.Cmd) {
	m, cmd := m.ask(whichItems, "Filter: ", "part of a name")
	m.input.SetValue(m.tabs.filter())
	return m, cmd
}

// typed passes on what the user types. A filter applies at once.
func (m Model) typed(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.asking == whichItems {
		m.tabs = m.tabs.filtered(m.input.Value())
	}
	return m, cmd
}
