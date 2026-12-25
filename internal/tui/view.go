package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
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
	m.details.SetContent(ansi.Wrap(text, m.width, ""))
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

func (m Model) top() string { return m.wrap(noticeStyle, app.Notice) }

// maxStatus is the most lines that an outcome may take from the tree.
const maxStatus = 3

func (m Model) bottom() string {
	lines := strings.Split(m.wrap(lipgloss.NewStyle(), m.statusLine()), "\n")
	if len(lines) > maxStatus {
		lines = append(lines[:maxStatus-1], "… in full under Problem")
	}
	switch m.asking {
	case nothing:
	case whetherToStart:
		lines = append(lines, m.wrap(lipgloss.NewStyle(), "Start in a new tmux window? "+m.offered.String()))
		if needs := m.offered.Needs(); needs != "" {
			lines = append(lines, m.wrap(lipgloss.NewStyle(), needs))
		}
	default:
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
	if m.doing != "" {
		parts = append(parts, m.busy.View()+m.doing)
	}
	for _, text := range []string{m.hint, m.status} {
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " · ")
}

func (m Model) help() string {
	switch {
	case m.asking != nothing:
		return "enter confirm · esc back"
	case m.reading:
		return "↑↓ scroll · d back · r run · q quit"
	default:
		return "↑↓ move · enter open · d details · a follow · u update · i import · r run · g agents · / find · q quit"
	}
}
