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
	noticeStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Yellow)
	titleStyle    = lipgloss.NewStyle().Bold(true)
	selectedStyle = lipgloss.NewStyle().Reverse(true)
	quietStyle    = lipgloss.NewStyle().Faint(true)
	bullishStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Green)
	bearishStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red)
)

// View draws the screen, with the notice first.
func (m Model) View() tea.View {
	body := m.page.View()
	if m.showsCompanies() {
		body = m.list()
	}
	rows := m.page.Height()
	body = lipgloss.NewStyle().Height(rows).MaxHeight(rows).MaxWidth(m.width).Render(body)
	screen := m.header() + "\n" + body + "\n" + m.footer()
	v := tea.NewView(screen)
	v.AltScreen = true
	v.WindowTitle = "marketpred"
	return v
}

func (m Model) header() string {
	return m.wrap(noticeStyle, app.Notice) + "\n\n" + m.wrap(titleStyle, "Long-term company forecasts") + "\n"
}

func (m Model) footer() string {
	return "\n" + m.wrap(lipgloss.NewStyle(), m.statusLine()) + "\n" + m.wrap(quietStyle, m.help())
}

func (m Model) wrap(style lipgloss.Style, text string) string {
	return style.Render(ansi.Wrap(text, m.width, ""))
}

// showsCompanies reports whether the list is on screen, also while waiting or typing.
func (m Model) showsCompanies() bool {
	return m.mode == choosing || m.mode == typing || m.mode == working && m.before == choosing
}

func (m Model) list() string {
	if len(m.companies) == 0 {
		return "No companies are followed yet. Press a to add one."
	}
	var lines []string
	for i, c := range m.companies {
		line := fmt.Sprintf(" %-8s %s ", c.Ticker, c.Name)
		if i == m.selected {
			line = selectedStyle.Render(line)
		}
		lines = append(lines, line)
	}
	first := max(0, min(m.selected-m.page.Height()/2, len(lines)-m.page.Height()))
	return strings.Join(lines[first:], "\n")
}

func (m Model) statusLine() string {
	switch m.mode {
	case working:
		return m.busy.View() + " " + m.doing + "..."
	case typing:
		return m.input.View()
	default:
		return m.status
	}
}

func (m Model) help() string {
	const pages = "c compare · e evidence · p past forecasts · u update data · a add · q quit"
	switch m.mode {
	case working:
		return "q quit"
	case typing:
		if m.status != "" {
			return m.status
		}
		return "enter follow · esc back"
	case reading:
		return "↑/↓ scroll · esc companies · " + pages
	default:
		return "↑/↓ choose · enter analyse · " + pages
	}
}

// paint colours the meter's marker by its side.
func paint(text string, lean float64) string {
	style := titleStyle
	if lean > 0 {
		style = bullishStyle
	} else if lean < 0 {
		style = bearishStyle
	}
	return strings.Replace(text, "●", style.Render("●"), 1)
}
