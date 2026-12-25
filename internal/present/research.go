package present

import (
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

// Calculations lays out finished calculations, and why others failed.
func Calculations(done []app.Calculation, failed []string) string {
	var p page
	p.line("%s", app.Notice)
	for _, c := range done {
		p.line("\n%s · %s", c.Title, c.Subject)
		p.WriteString(Calculation(c))
	}
	p.list("Failed", failed)
	return p.String()
}

// Calculation lays out the body of one calculation.
func Calculation(c app.Calculation) string {
	var p page
	var rows [][]string
	for _, l := range c.Lines {
		rows = append(rows, []string{l.Label, l.Text})
	}
	rows = append(rows, []string{"Trust", c.Evidence})
	p.table(rows)
	p.line("  %d months · %s to %s · %s · calculated %s", c.Months, c.From, c.To, c.Data, c.Made)
	return p.String()
}

// Notes lays out what was noted from outside sources.
func Notes(all []app.Note) string {
	var p page
	p.line("%s", app.Notice)
	if len(all) == 0 {
		p.line("\nNo notes yet. An agent can add them.")
		return p.String()
	}
	p.line("\nNotes from outside sources, not checked by this program. No forecast uses them.")
	for _, n := range all {
		p.line("\n%s · %s\n  %s", n.Made, n.Source, strings.ReplaceAll(n.Text, "\n", "\n  "))
	}
	return p.String()
}

// Opinions lays out what agents concluded about a company.
func Opinions(all []app.Opinion) string {
	var p page
	p.line("%s", app.Notice)
	if len(all) == 0 {
		p.line("\nNo opinions yet. An agent that researches the company can add one.")
		return p.String()
	}
	p.line("\nOpinions of agents, untested. No forecast uses them.")
	for _, o := range all {
		p.line("\n%s · %s · %s\n  %s", o.Made, o.Author, o.Lean, strings.ReplaceAll(o.Text, "\n", "\n  "))
	}
	return p.String()
}
