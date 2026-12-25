// Package agents starts AI agents in new tmux windows, each on one of the plugin's skills.
package agents

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Agent is a program that can follow the plugin's skills.
type Agent struct {
	name    string
	program string
	start   func(Setup, Task) (words, settings []string, err error)
	needs   func(Setup) string
}

// Name returns what the agent is called.
func (a Agent) Name() string { return a.name }

// Needs says what the user must do once before the first run. It is empty if nothing.
func (a Agent) Needs(s Setup) string {
	if a.needs == nil {
		return ""
	}
	return a.needs(s)
}

// Installed reports whether the agent's program is on this computer.
func (a Agent) Installed() bool {
	_, err := exec.LookPath(a.program)
	return err == nil
}

// All returns every agent that is supported.
func All() []Agent {
	return []Agent{
		{name: "Claude Code", program: "claude", start: claude},
		{name: "OpenCode", program: "opencode", start: openCode},
		{name: "Antigravity", program: "agy", start: antigravity, needs: func(s Setup) string {
			return "Install the plugin once: agy plugin install " + quoted(s.plugin)
		}},
	}
}

// Task is a skill to follow, for some companies or for all.
type Task struct {
	skill   string
	tickers []domain.Ticker
}

const (
	analyse  = "analyse-company"
	research = "research-company"
)

// Skills returns the names of the plugin's skills.
func Skills() []string { return []string{"daily-refresh", analyse, research, "explain-evidence"} }

// NewTask returns a task. Tickers are optional, except to analyse or research a company.
func NewTask(skill string, tickers ...domain.Ticker) (Task, error) {
	if !slices.Contains(Skills(), skill) {
		return Task{}, fmt.Errorf("there is no skill %q", skill)
	}
	if (skill == analyse || skill == research) && len(tickers) == 0 {
		return Task{}, fmt.Errorf("say which company to %s", strings.TrimSuffix(skill, "-company"))
	}
	return Task{skill, slices.Clone(tickers)}, nil
}

// Skill returns the name of the skill.
func (t Task) Skill() string { return t.skill }

// after returns the text followed by the tickers.
func (t Task) after(text string) string {
	for _, ticker := range t.tickers {
		text += " " + ticker.String()
	}
	return text
}

// claude loads the plugin for this session only, which needs no installation.
func claude(s Setup, t Task) (words, settings []string, err error) {
	return []string{"--plugin-dir", s.plugin, t.after("/marketpred:" + t.skill)}, nil, nil
}

// openCode gets the skills and the server in a variable, which it adds to the user's own
// settings.
func openCode(s Setup, t Task) (words, settings []string, err error) {
	config, err := json.Marshal(map[string]any{
		"mcp": map[string]any{"marketpred": map[string]any{
			"type": "local", "command": []string{s.program, "mcp"},
		}},
		"skills": map[string]any{"paths": []string{filepath.Join(s.plugin, "skills")}},
	})
	return []string{"--prompt", t.after("Use the skill " + t.skill + ".")},
		[]string{"OPENCODE_CONFIG_CONTENT=" + string(config)}, err
}

func antigravity(_ Setup, t Task) (words, settings []string, err error) {
	return []string{"-i", t.after("/" + t.skill)}, nil, nil
}

// Run is a command that is ready to start.
type Run struct {
	name     string
	settings []string // NAME=value
	words    []string // the program and its arguments
	path     string   // where the window looks for programs
	needs    string
}

// Prepare returns the command that starts a task. The search path is the user's own. No
// option that skips the agent's own questions for permission is ever part of it.
func (a Agent) Prepare(s Setup, t Task, searchPath string) (Run, error) {
	program, err := exec.LookPath(a.program)
	if err != nil {
		return Run{}, fmt.Errorf("%s is not installed: %w", a.name, err)
	}
	words, settings, err := a.start(s, t)
	if err != nil {
		return Run{}, err
	}
	return Run{
		name:     t.skill,
		settings: append(settings, s.settings...),
		words:    append([]string{program}, words...),
		// The plugin starts market by name. The window must find the link to this one first.
		path:  s.bin + string(filepath.ListSeparator) + searchPath,
		needs: a.Needs(s),
	}, nil
}

// Needs says what the user must do once before the first run. It is empty if nothing.
func (r Run) Needs() string { return r.needs }

// Window returns the name of the window that the command runs in.
func (r Run) Window() string { return r.name }

// String returns the command as the user would type it, without the settings.
func (r Run) String() string {
	words := make([]string, len(r.words))
	for i, w := range r.words {
		words[i] = quoted(w)
	}
	return strings.Join(words, " ")
}

func quoted(word string) string {
	if !strings.ContainsAny(word, " \"'$\\;&|<>*?()") {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
