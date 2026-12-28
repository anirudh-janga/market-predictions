package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/outline"
)

var (
	noticeStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow)
	titleStyle  = lipgloss.NewStyle().Bold(true)
	quietStyle  = lipgloss.NewStyle().Faint(true)
)

// rows is what the lines at the top and bottom leave. Those wrap, so that the notice and
// problems can always be read in full.
func (m Model) rows() int {
	return max(m.height-lipgloss.Height(m.top())-lipgloss.Height(m.bottom()), 1)
}

// fit gives the tree and the details the same space, as only one of them shows at a time,
// and the details their text.
func (m Model) fit() Model {
	m.input.SetWidth(max(m.width-ansi.StringWidth(m.input.Prompt)-1, 1)) // the last column is for the cursor
	rows := m.rows()
	m.tree = m.tree.SetSize(m.width, rows)
	_, text := m.outline.Detail(m.tree.Selected())
	m.details.SetWidth(m.width)
	m.details.SetHeight(rows - 1) // the title takes one
	m.details.SetContent(indented(text, m.width))
	return m
}

// View draws the screen, with the notice first.
func (m Model) View() tea.View {
	body := m.tree.View()
	if m.reading {
		body = m.title() + "\n" + m.details.View()
	}
	v := tea.NewView(m.top() + "\n" + block(body, m.width, m.rows()) + "\n" + m.bottom())
	v.AltScreen = true
	v.WindowTitle = "market"
	return v
}

func (m Model) title() string {
	title, _ := m.outline.Detail(m.tree.Selected())
	return titleStyle.Render(ansi.Truncate(title, m.width, "…"))
}

// block cuts or fills text to an exact size.
func block(text string, width, height int) string {
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Height(height).MaxHeight(height).Render(text)
}

func (m Model) top() string {
	return m.wrap(noticeStyle, app.Notice) + "\n" + m.wrap(lipgloss.NewStyle(), m.state.StatusLine())
}

// maxStatus is the most lines that an outcome may take from the tree.
const maxStatus = 3

func (m Model) bottom() string {
	lines := strings.Split(m.wrap(lipgloss.NewStyle(), m.statusLine()), "\n")
	if len(lines) > maxStatus {
		lines = append(lines[:maxStatus-1], "… in full under Problem")
	}
	if m.asking != nothing {
		lines = append(lines, m.input.View())
	}
	return strings.Join(lines, "\n") + "\n" + m.legend()
}

// legend breaks lines between keys, so that each stays beside what it does.
func (m Model) legend() string {
	const gap = " · "
	keys := strings.Split(m.help(), gap)
	text, line := keys[0], keys[0]
	for _, key := range keys[1:] {
		if ansi.StringWidth(line+gap+key) > m.width {
			text, line = text+"\n"+key, key
			continue
		}
		text, line = text+gap+key, line+gap+key
	}
	return m.wrap(quietStyle, text)
}

func (m Model) wrap(style lipgloss.Style, text string) string {
	return style.Render(ansi.Wrap(text, m.width, ""))
}

func (m Model) statusLine() string {
	var parts []string
	if len(m.work) > 0 {
		parts = append(parts, m.busy.View()+m.work[0].doing)
	}
	if n := len(m.work) - 1; n > 0 {
		parts = append(parts, fmt.Sprintf("%d waiting", n))
	}
	for _, text := range []string{m.hint, m.status} {
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " · ")
}

func (m Model) help() string {
	path := m.tree.Selected()
	_, added := m.state.Subject(path)
	_, listed := m.state.Candidate(path)
	switch {
	case m.asking != nothing:
		return "enter confirm · esc back"
	case m.reading && added:
		return "↑↓ scroll · esc back · r analyse again · i import prices · x remove · q quit"
	case m.reading:
		return "↑↓ scroll · esc back · q quit"
	case added:
		return "↑↓ move · enter open · r analyse again · x remove · / find · q quit"
	case listed:
		return "↑↓ move · enter add and analyse · esc back · / find · q quit"
	case len(path) == 1 && path[0] == outline.Stocks:
		return "↑↓ move · enter open · a add by ticker · r analyse all again · q quit"
	default:
		return "↑↓ move · enter open · a add by ticker · / find · q quit"
	}
}

// indented wraps each line so that what follows stays below its start.
func indented(text string, width int) string {
	var out []string
	for line := range strings.SplitSeq(text, "\n") {
		rest := strings.TrimLeft(line, " ")
		indent := line[:len(line)-len(rest)]
		if len(indent) >= width {
			indent = ""
		}
		for part := range strings.SplitSeq(ansi.Wrap(rest, width-len(indent), ""), "\n") {
			out = append(out, indent+part)
		}
	}
	return strings.Join(out, "\n")
}
