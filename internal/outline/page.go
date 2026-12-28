package outline

import (
	"fmt"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// section is a part of a page of details.
type section struct {
	heading string
	lines   []string
}

// page sets sections below one another, leaving out those with nothing to say.
func page(sections ...section) []string {
	var out []string
	for _, s := range sections {
		if len(s.lines) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, s.heading)
		for line := range strings.SplitSeq(strings.Join(s.lines, "\n"), "\n") { // text from agents has lines of its own
			out = append(out, strings.TrimRight("  "+line, " "))
		}
	}
	return out
}

// calculations shows the results about a company or the market, and why others are missing.
func (s State) calculations(subject string) section {
	out := section{heading: "Calculations · no prediction uses them"}
	for _, k := range s.Kinds {
		i := slices.IndexFunc(s.Calculations[subject], func(c app.Calculation) bool { return c.Kind == k.Name })
		if i < 0 {
			continue
		}
		c := s.Calculations[subject][i]
		out.lines = append(out.lines, k.Title)
		for _, l := range c.Lines {
			out.lines = append(out.lines, "  "+l.Label+" · "+l.Text)
		}
		out.lines = append(out.lines, "  trust · "+c.Evidence, fmt.Sprintf("  %d months · %s to %s · %s", c.Months, c.From, c.To, c.Data))
	}
	if failed := s.Failures[subject]; len(failed) > 0 {
		out.lines = append(append(out.lines, "Not possible"), bullets(failed)...)
	}
	return out
}

// agents shows what agents concluded and noted, apart from what the models say.
func (s State) agents(subject string) section {
	out := section{heading: "From agents · untested, no prediction uses it"}
	for _, o := range s.Opinions[subject] {
		out.lines = append(out.lines, o.Lean+" · "+o.Author+" · "+o.Made, o.Text, "")
	}
	for _, n := range s.Notes[subject] {
		out.lines = append(out.lines, "note · "+n.Made, n.Text, "source · "+n.Source, "")
	}
	if n := len(out.lines); n > 0 {
		out.lines = out.lines[:n-1]
	}
	return out
}

// run says how the agent at work on a stock is doing, or why the last one failed. It comes
// first on the page, as the user started it.
func (s State) run(ticker string) section {
	switch a := s.Agents[ticker]; {
	case a.Doing != "":
		return section{"Agent", []string{tree.Working.String() + " working now · " + a.Doing}}
	case a.Problem != "":
		return section{"Agent", []string{tree.Failed.String() + " the last agent did not finish · g tries again", a.Problem}}
	}
	return section{}
}

// research is what agents found out about a stock, or how to have one do so.
func (s State) research(ticker string) section {
	out := s.agents(ticker)
	if len(out.lines) == 0 {
		out.lines = []string{"None yet · g starts one, which uses your own Claude account"}
	}
	return out
}
