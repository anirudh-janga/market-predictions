package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// rows is what the lines at the top and bottom leave. Those wrap, so that the notice and
// problems can always be read in full.
func (m Model) rows() int {
	return max(m.height-lipgloss.Height(m.top())-lipgloss.Height(m.bottom()), 1)
}

// fit gives the tree the space that is left.
func (m Model) fit() Model {
	m.input.SetWidth(max(m.width-ansi.StringWidth(m.input.Prompt)-1, 1)) // the last column is for the cursor
	m.tabs = m.tabs.with(m.tabs.tree().SetSize(m.width, m.rows()))
	return m
}

// View draws the screen, with the notice first.
func (m Model) View() tea.View {
	body := m.tabs.tree().View()
	if len(m.tabs.selected()) == 1 {
		body = m.tabs.all[m.tabs.current].empty
		if m.tabs.filter() != "" {
			body = "Nothing here matches the filter."
		}
	}
	v := tea.NewView(m.top() + "\n" + block(body, m.width, m.rows()) + "\n" + m.bottom())
	v.AltScreen = true
	v.WindowTitle = "market"
	return v
}

// block cuts or fills text to an exact size.
func block(text string, width, height int) string {
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Height(height).MaxHeight(height).Render(text)
}

// roomy is the lowest screen that gets a blank line, progress bars and the list of all keys.
const roomy = 18

func (m Model) top() string {
	lines := []string{m.notice(), m.header(), m.tabBar()}
	if m.height >= roomy {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

// notice draws the notice in a box, or in one line once the user has folded it. A small screen
// has no room for the box.
func (m Model) notice() string {
	const narrow = 30
	switch {
	case m.folded:
		return m.flow([]string{m.styles.notice.Render("▸ " + app.ShortNotice), m.styles.quiet.Render("n unfolds")})
	case m.height < roomy || m.width < narrow:
		return m.wrap(m.styles.notice, app.Notice)
	default:
		text := m.styles.notice.Render(app.Notice) + m.styles.quiet.Render(" · n folds")
		return m.styles.banner.Width(m.width).Render(text)
	}
}

// header names the program and says how its data and worker are.
func (m Model) header() string {
	parts := []string{m.styles.brand.Render("market")}
	for _, f := range m.state.Health() {
		text := m.styles.quiet.Render(f.Text)
		if f.Status != tree.None {
			text = m.styles.tree.Signs[f.Status].Render(f.Status.String()) + " " + text
		}
		parts = append(parts, text)
	}
	return m.flow(parts)
}

// tabBar names the tabs with their keys. The current one is underlined, to be seen without colour.
func (m Model) tabBar() string {
	names := make([]string, len(m.tabs.all))
	for i, t := range m.tabs.all {
		style := m.styles.quiet
		if i == m.tabs.current {
			style = m.styles.active
		}
		names[i] = style.Render(fmt.Sprintf("%d %s", i+1, t.title))
		switch {
		case t.badge.Alarm:
			names[i] += m.styles.alarm.Render(fmt.Sprintf(" %d!", t.badge.Count))
		case t.badge.Count > 0:
			names[i] += m.styles.quiet.Render(fmt.Sprintf(" %d", t.badge.Count))
		}
	}
	return m.flow(names)
}

// maxStatus is the most lines that an outcome may take from the tree.
const maxStatus = 3

func (m Model) bottom() string {
	lines := strings.Split(m.wrap(m.styles.status, m.statusLine()), "\n")
	if len(lines) > maxStatus {
		lines = append(lines[:maxStatus-1], "… in full under Problem in the Data tab")
	}
	if bars := m.meter.view(m.width, m.styles); bars != "" && len(m.work) > 0 && m.height >= roomy {
		lines = append(lines, bars)
	}
	switch filter := m.tabs.filter(); {
	case m.asking != nothing:
		lines = append(lines, m.input.View())
	case filter != "":
		lines = append(lines, ansi.Truncate(m.styles.accent.Render("filter: "+filter)+m.styles.quiet.Render(" · esc clears"), m.width, "…"))
	}
	return strings.Join(lines, "\n") + "\n" + m.help()
}

// flow puts dots between parts, and breaks lines between them so that each stays whole.
func (m Model) flow(parts []string) string {
	gap := m.styles.dot.Render(" · ")
	text, line := parts[0], parts[0]
	for _, part := range parts[1:] {
		if ansi.StringWidth(line+gap+part) > m.width {
			text, line = text+"\n"+part, part
			continue
		}
		text, line = text+gap+part, line+gap+part
	}
	return ansi.Wrap(text, m.width, "")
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
