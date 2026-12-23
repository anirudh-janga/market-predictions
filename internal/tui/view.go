package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
	fit := lipgloss.NewStyle().MaxWidth(m.width)
	screen := strings.Join([]string{
		fit.Render(noticeStyle.Render(app.Notice)),
		"",
		fit.Render(titleStyle.Render("Long-term company forecasts")),
		"",
		lipgloss.NewStyle().Height(m.page.Height()).MaxHeight(m.page.Height()).MaxWidth(m.width).Render(body),
		"",
		fit.Render(m.statusLine()),
		fit.Render(quietStyle.Render(m.help())),
	}, "\n")
	v := tea.NewView(screen)
	v.AltScreen = true
	v.WindowTitle = "marketpred"
	return v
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
		if m.status == "" {
			return m.input.View()
		}
		return m.input.View() + "  " + m.status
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
