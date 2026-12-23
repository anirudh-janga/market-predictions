package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/anirudh-janga/market-predictions/internal/agents"
	"github.com/anirudh-janga/market-predictions/internal/outline"
)

// Launcher starts AI agents in windows of their own.
type Launcher interface {
	Options() []agents.Option
	Prepare(agent, skill, ticker string) (agents.Run, error)
	Start(ctx context.Context, r agents.Run) error
}

// offerAgent shows the exact command for a job, to be confirmed before it runs.
func (m Model) offerAgent(job outline.Job) Model {
	run, err := m.jobs.launcher.Prepare(job.Agent, job.Skill, job.Ticker)
	for _, o := range m.jobs.launcher.Options() { // what is missing says more than the error
		if o.Name == job.Agent && o.Missing != "" {
			m.hint = o.Missing
			return m
		}
	}
	if err != nil {
		m.hint = "Problem: " + err.Error()
		return m
	}
	m.asking, m.offered = whetherToStart, run
	return m
}

func (m Model) startAgent() (Model, tea.Cmd) {
	run := m.offered
	m = m.stopAsking()
	return m, func() tea.Msg { return started{run, m.jobs.launcher.Start(m.jobs.ctx, run)} }
}

// started is the outcome of opening an agent's window. The agent itself runs on.
type started struct {
	run agents.Run
	err error
}

func (m Model) showStarted(msg started) Model {
	if msg.err != nil {
		m.status, m.state.Problem = "Problem: "+msg.err.Error(), msg.err.Error()
		return m.arrange()
	}
	m.status = "Started in the window " + msg.run.Window() + " · what it stores appears here"
	return m
}

func (j jobs) agents() []outline.Agent {
	var out []outline.Agent
	for _, o := range j.launcher.Options() {
		out = append(out, outline.Agent{Name: o.Name, Missing: o.Missing})
	}
	return out
}
