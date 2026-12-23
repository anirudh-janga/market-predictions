package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

var (
	noticeStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow)
	titleStyle   = lipgloss.NewStyle().Bold(true)
	readingStyle = lipgloss.NewStyle().Bold(true).Reverse(true)
	quietStyle   = lipgloss.NewStyle().Faint(true)
)

// narrow is the width below which the details go under the tree and not beside it.
const narrow = 70

// layout is the space for each part of the screen.
type layout struct {
	stacked                   bool
	treeWidth, treeHeight     int
	detailWidth, detailHeight int // without the title
}

// layout shares out what the lines at the top and bottom leave. Those wrap, so that the
// notice and problems can always be read in full.
func (m Model) layout() layout {
	rows := max(m.height-lipgloss.Height(m.top())-lipgloss.Height(m.bottom()), 1)
	if m.width < narrow {
		upper := max(rows*3/5, 1)
		return layout{true, m.width, upper, m.width, max(rows-upper-1, 0)}
	}
	left := min(m.width*45/100, 60)
	return layout{false, left, rows, m.width - left - 2, max(rows-1, 0)}
}

// fit gives the tree and the details their space, and the details their text.
func (m Model) fit() Model {
	m.input.SetWidth(max(m.width-ansi.StringWidth(m.input.Prompt)-1, 1)) // the last column is for the cursor
	l := m.layout()
	m.tree = m.tree.SetSize(l.treeWidth, l.treeHeight)
	_, text := m.outline.Detail(m.tree.Selected())
	m.details.SetWidth(l.detailWidth)
	m.details.SetHeight(l.detailHeight)
	m.details.SetContent(ansi.Wrap(text, l.detailWidth, ""))
	return m
}

// View draws the screen, with the notice first.
func (m Model) View() tea.View {
	l := m.layout()
	items := block(m.tree.View(), l.treeWidth, l.treeHeight)
	details := m.title(l.detailWidth)
	if l.detailHeight > 0 {
		details += "\n" + block(m.details.View(), l.detailWidth, l.detailHeight)
	}
	body := items + "\n" + details
	if !l.stacked {
		line := quietStyle.Render(strings.TrimSuffix(strings.Repeat("│ \n", l.treeHeight), "\n"))
		body = lipgloss.JoinHorizontal(lipgloss.Top, items, line, details)
	}
	v := tea.NewView(m.top() + "\n" + body + "\n" + m.bottom())
	v.AltScreen = true
	v.WindowTitle = "marketpred"
	return v
}

func (m Model) title(width int) string {
	title, _ := m.outline.Detail(m.tree.Selected())
	style := titleStyle
	if m.reading {
		style = readingStyle
	}
	return style.Render(ansi.Truncate(title, width, "…"))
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
	return strings.Join(lines, "\n") + "\n" + m.wrap(quietStyle, m.help())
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
		return "↑↓ scroll · esc back · r run · q quit"
	default:
		return "↑↓ move · enter open · a follow · u update · i import · r run · g agents · / find · q quit"
	}
}
