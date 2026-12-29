package tui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// shortcut is a key and what it does.
type shortcut struct{ key, does string }

// every is all keys, in columns. The last columns are left out where they do not fit.
var every = [][]shortcut{
	{{"↑↓", "move"}, {"enter", "open or close"}, {"esc", "close"}, {"tab", "next tab"}, {"1-5", "go to a tab"}, {"q", "quit"}},
	{{"/", "filter this tab"}, {"a", "add by ticker"}, {"R", "analyse all"}, {"t", "token for prices"}, {"?", "fewer keys"}},
	{{"g", "start or stop agent"}, {"r", "analyse again"}, {"i", "import prices"}, {"x", "remove"}, {"n", "fold notice"}},
}

// help shows the keys that matter for what is selected, or all of them.
func (m Model) help() string {
	if m.allKeys && m.asking == nothing && m.height >= roomy {
		return m.everyKey()
	}
	var parts []string
	for _, s := range m.shortcuts() {
		parts = append(parts, m.shortcut(s))
	}
	return m.flow(parts)
}

func (m Model) shortcut(s shortcut) string {
	return m.styles.plain.Render(s.key) + " " + m.styles.quiet.Render(s.does)
}

func (m Model) shortcuts() []shortcut {
	if m.asking == whichItems {
		return []shortcut{{"enter", "confirm"}, {"esc", "clear"}}
	}
	if m.asking != nothing {
		return []shortcut{{"enter", "confirm"}, {"esc", "back"}}
	}
	path := m.tabs.selected()
	ticker, added := m.state.Subject(path)
	_, listed := m.state.Candidate(path)
	agent := shortcut{"g", "agent"}
	if m.agents.stops[ticker] != nil {
		agent.does = "stop agent"
	}
	var here []shortcut
	switch {
	case added:
		here = []shortcut{{"enter", "open/close"}, {"/", "filter"}, agent, {"r", "analyse"}, {"x", "remove"}}
	case listed:
		here = []shortcut{{"enter", "add and analyse"}, {"tab", "next tab"}, {"/", "filter"}}
	default:
		here = []shortcut{{"enter", "open/close"}, {"tab", "next tab"}, {"/", "filter"}, {"a", "add by ticker"}}
	}
	return append(here, shortcut{"?", "keys"}, shortcut{"q", "quit"})
}

func (m Model) everyKey() string {
	var columns []string
	for _, group := range every {
		widest := slices.MaxFunc(group, func(a, b shortcut) int { return ansi.StringWidth(a.key) - ansi.StringWidth(b.key) })
		var lines []string
		for _, s := range group {
			s.key += strings.Repeat(" ", ansi.StringWidth(widest.key)-ansi.StringWidth(s.key))
			lines = append(lines, m.shortcut(s)+"   ")
		}
		next := append(slices.Clone(columns), strings.Join(lines, "\n"))
		if len(columns) > 0 && lipgloss.Width(lipgloss.JoinHorizontal(lipgloss.Top, next...)) > m.width {
			break
		}
		columns = next
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, columns...)
}
