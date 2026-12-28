package tui

import (
	"context"
	"maps"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/outline"
)

// Researcher has an AI agent research a stock.
type Researcher interface {
	Research(ctx context.Context, ticker string, watch func(doing string)) error
}

// agents starts research and follows it. It does not wait in line with other work, because
// it takes minutes.
type agents struct {
	ctx        context.Context // of the program
	researcher Researcher
	stops      map[string]context.CancelFunc // of those running, by ticker
}

// stopping is what an agent does between being told to stop and having done so.
const stopping = "stopping"

// agentMoved is what an agent is doing now.
type agentMoved struct {
	ticker, doing string
	next          tea.Cmd // waits for what comes after
}

// agentEnded is the end of an agent's work.
type agentEnded struct {
	ticker string
	err    error
}

// start returns the agents with one more, and the command that follows it.
func (a agents) start(ticker string) (agents, tea.Cmd) {
	ctx, stop := context.WithCancel(a.ctx)
	a.stops = copied(a.stops)
	a.stops[ticker] = stop
	feed := make(chan tea.Msg)
	send := func(msg tea.Msg) {
		select {
		case feed <- msg:
		case <-a.ctx.Done(): // nobody listens any more
		}
	}
	next := func() tea.Msg {
		select {
		case msg := <-feed:
			return msg
		case <-a.ctx.Done():
			return nil
		}
	}
	return a, func() tea.Msg {
		go func() {
			defer stop()
			err := a.researcher.Research(ctx, ticker, func(doing string) { send(agentMoved{ticker, doing, next}) })
			send(agentEnded{ticker, err})
		}()
		return next()
	}
}

func (a agents) ended(ticker string) agents {
	a.stops = copied(a.stops)
	delete(a.stops, ticker)
	return a
}

func (a agents) running() []string { return slices.Sorted(maps.Keys(a.stops)) }

// research starts an agent on the selected stock, or stops the one that is at work on it.
func (m Model) research() (Model, tea.Cmd) {
	ticker, ok := m.state.Subject(m.tabs.selected())
	if !ok {
		m.hint = "Choose one of your stocks first"
		return m, nil
	}
	if m.agents.stops[ticker] != nil {
		return m.stopAgent(ticker), nil
	}
	var cmd tea.Cmd
	m.agents, cmd = m.agents.start(ticker)
	return m.note(ticker, outline.Agent{Doing: "starting"}), tea.Batch(cmd, m.busy.Tick)
}

// stopAgent asks the agent on a stock to end, if there is one. It shows until it has.
func (m Model) stopAgent(ticker string) Model {
	stop := m.agents.stops[ticker]
	if stop == nil {
		return m
	}
	stop()
	return m.note(ticker, outline.Agent{Doing: stopping})
}

// note keeps how the agent on a stock is doing.
func (m Model) note(ticker string, a outline.Agent) Model {
	m.state.Agents = copied(m.state.Agents)
	m.state.Agents[ticker] = a
	return m.arrange()
}

func (m Model) finishAgent(msg agentEnded) Model {
	m.agents = m.agents.ended(msg.ticker)
	switch {
	case msg.err == nil:
		m.status = "The agent finished " + msg.ticker + " · open the stock to read its opinion"
		return m.note(msg.ticker, outline.Agent{})
	case m.state.Agents[msg.ticker].Doing == stopping:
		m.status = "The agent on " + msg.ticker + " was stopped · what it stored is kept"
		return m.note(msg.ticker, outline.Agent{})
	default:
		m.status = "The agent on " + msg.ticker + " did not finish · open the stock to see why"
		return m.note(msg.ticker, outline.Agent{Problem: msg.err.Error()})
	}
}

// quit ends the program. Agents end with it, so it takes a second press while any runs.
func (m Model) quit() (Model, tea.Cmd) {
	if len(m.agents.stops) == 0 || m.leaving {
		return m, tea.Quit
	}
	m.leaving = true
	m.hint = "An agent is still working · press q again to stop it and quit"
	return m, nil
}
