package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// styles is how everything looks. All colours are here: greys and one accent, so that the
// eye goes to what is selected, and to what went well or wrong.
type styles struct {
	tree tree.Styles

	notice, banner, brand, active, plain, quiet, dot, status, accent, alarm lipgloss.Style
}

// newStyles returns the look for a dark or a light terminal.
func newStyles(dark bool) styles {
	pick := lipgloss.LightDark(dark)
	colour := func(light, dark string) lipgloss.Style {
		return lipgloss.NewStyle().Foreground(pick(lipgloss.Color(light), lipgloss.Color(dark)))
	}
	var (
		accent = colour("#2563eb", "#7aa6da")
		muted  = colour("#6b7280", "#8a8f98")
		subtle = colour("#9ca3af", "#5c6370")
		warn   = colour("#b45309", "#e5c07b")
		good   = colour("#15803d", "#a3be8c")
		bad    = colour("#b91c1c", "#e06c75")
	)
	return styles{
		tree: tree.Styles{
			Cursor: accent.Bold(true), Guide: subtle, Title: lipgloss.NewStyle().Bold(true), Note: muted,
			Signs: map[tree.Status]lipgloss.Style{tree.Ready: good, tree.Working: accent, tree.Empty: subtle, tree.Failed: bad},
		},
		notice: warn.Bold(true),
		banner: lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(warn.GetForeground()).Padding(0, 1),
		brand:  accent.Bold(true), active: accent.Bold(true).Underline(true),
		plain: lipgloss.NewStyle(), quiet: muted, dot: subtle, status: muted.Italic(true), accent: accent, alarm: warn,
	}
}
