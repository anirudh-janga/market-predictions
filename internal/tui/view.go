package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

var (
	noticeStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow)
	titleStyle  = lipgloss.NewStyle().Bold(true)
	activeStyle = lipgloss.NewStyle().Bold(true).Reverse(true)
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
	m.tabs = m.tabs.with(m.tabs.tree().SetSize(m.width, rows))
	_, text := m.outline.Detail(m.tabs.selected())
	m.details.SetWidth(m.width)
	m.details.SetHeight(rows - 1) // the title takes one
	m.details.SetContent(indented(text, m.width))
	return m
}

// View draws the screen, with the notice first.
func (m Model) View() tea.View {
	body := m.tabs.tree().View()
	if m.reading {
		body = m.title() + "\n" + m.details.View()
	} else if len(m.tabs.selected()) == 1 { // the tab is empty, and its details say why
		body = m.details.View()
	}
	v := tea.NewView(m.top() + "\n" + block(body, m.width, m.rows()) + "\n" + m.bottom())
	v.AltScreen = true
	v.WindowTitle = "market"
	return v
}

func (m Model) title() string {
	title, _ := m.outline.Detail(m.tabs.selected())
	return titleStyle.Render(ansi.Truncate(title, m.width, "…"))
}

// block cuts or fills text to an exact size.
func block(text string, width, height int) string {
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Height(height).MaxHeight(height).Render(text)
}

func (m Model) top() string {
	return m.wrap(noticeStyle, app.Notice) + "\n" + m.wrap(lipgloss.NewStyle(), m.state.StatusLine()) + "\n" + m.tabBar()
}

// tabBar names the tabs with their keys. Brackets mark the current one without colour.
func (m Model) tabBar() string {
	names := make([]string, len(m.tabs.all))
	for i, t := range m.tabs.all {
		names[i] = fmt.Sprintf(" %d %s ", i+1, t.title)
		if i == m.tabs.current {
			names[i] = activeStyle.Render(fmt.Sprintf("[%d %s]", i+1, t.title))
		}
	}
	return ansi.Wrap(m.flow(names, " "), m.width, "")
}

// roomForBars is the lowest screen that shows progress bars.
const roomForBars = 18

// maxStatus is the most lines that an outcome may take from the tree.
const maxStatus = 3

func (m Model) bottom() string {
	lines := strings.Split(m.wrap(lipgloss.NewStyle(), m.statusLine()), "\n")
	if len(lines) > maxStatus {
		lines = append(lines[:maxStatus-1], "… in full under Problem in the Data tab")
	}
	if bars := m.meter.view(m.width); bars != "" && len(m.work) > 0 && m.height >= roomForBars {
		lines = append(lines, bars)
	}
	if m.asking != nothing {
		lines = append(lines, m.input.View())
	}
	return strings.Join(lines, "\n") + "\n" + m.legend()
}

func (m Model) legend() string {
	const gap = " · "
	return m.wrap(quietStyle, m.flow(strings.Split(m.help(), gap), gap))
}

// flow breaks lines between parts, so that each stays whole.
func (m Model) flow(parts []string, gap string) string {
	text, line := parts[0], parts[0]
	for _, part := range parts[1:] {
		if ansi.StringWidth(line+gap+part) > m.width {
			text, line = text+"\n"+part, part
			continue
		}
		text, line = text+gap+part, line+gap+part
	}
	return text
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
	for _, ticker := range m.agents.running() {
		parts = append(parts, m.busy.View()+"Agent on "+ticker+": "+m.state.Agents[ticker].Doing)
	}
	for _, text := range []string{m.hint, m.status, m.found} {
		if text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " · ")
}

func (m Model) help() string {
	path := m.tabs.selected()
	ticker, added := m.state.Subject(path)
	agent := "g agent analysis"
	if m.agents.stops[ticker] != nil {
		agent = "g stop agent"
	}
	_, listed := m.state.Candidate(path)
	switch {
	case m.asking != nothing:
		return "enter confirm · esc back"
	case m.reading && added:
		return "↑↓ scroll · esc back · " + agent + " · r analyse again · i import prices · x remove · q quit"
	case m.reading:
		return "↑↓ scroll · esc back · q quit"
	case added:
		return "↑↓ move · tab next view · enter open · " + agent + " · r analyse again · R all · x remove · / find · q quit"
	case listed:
		return "↑↓ move · tab next view · enter add and analyse · / find · q quit"
	default:
		return "↑↓ move · tab next view · enter open · a add by ticker · / find · q quit"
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
