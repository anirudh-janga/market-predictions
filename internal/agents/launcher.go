package agents

import (
	"context"
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Launcher starts agents next to the running program.
type Launcher struct {
	dir, program, database string
	getenv                 func(string) string
}

// NewLauncher returns a launcher. The plugin is unpacked in dir when an agent is first
// started. The function reads environment variables.
func NewLauncher(dir, program, database string, getenv func(string) string) *Launcher {
	return &Launcher{dir, program, database, getenv}
}

// Option is an agent the user can choose.
type Option struct {
	Name    string
	Missing string // why it cannot be started; empty if it can
}

// Options lists every supported agent, also those that cannot be started here.
func (l *Launcher) Options() []Option {
	_, outside := FindTmux(l.getenv)
	var out []Option
	for _, a := range All() {
		o := Option{Name: a.Name()}
		switch {
		case !a.Installed():
			o.Missing = a.program + " is not installed"
		case outside != nil:
			o.Missing = outside.Error()
		}
		out = append(out, o)
	}
	return out
}

// Prepare returns the command that starts an agent on a skill, for showing it first. The
// ticker may be empty.
func (l *Launcher) Prepare(agent, skill, ticker string) (Run, error) {
	i := slices.IndexFunc(All(), func(a Agent) bool { return a.name == agent })
	if i < 0 {
		return Run{}, fmt.Errorf("there is no agent %q", agent)
	}
	var tickers []domain.Ticker
	if ticker != "" {
		t, err := domain.NewTicker(ticker)
		if err != nil {
			return Run{}, err
		}
		tickers = append(tickers, t)
	}
	task, err := NewTask(skill, tickers...)
	if err != nil {
		return Run{}, err
	}
	settings := []string{"MARKETPRED_DB=" + l.database}
	if python := l.getenv("MARKETPRED_PYTHON"); python != "" { // a new window does not inherit it
		settings = append(settings, "MARKETPRED_PYTHON="+python)
	}
	setup, err := NewSetup(l.dir, l.program, settings...)
	if err != nil {
		return Run{}, err
	}
	return All()[i].Prepare(setup, task, l.getenv("PATH"))
}

// Start opens a window with the command and switches to it.
func (l *Launcher) Start(ctx context.Context, r Run) error {
	tmux, err := FindTmux(l.getenv)
	if err != nil {
		return err
	}
	return tmux.Open(ctx, r)
}
