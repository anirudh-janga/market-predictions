package outline

import (
	"fmt"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// calculations holds the results about a company or the market, and why others are missing.
func (s State) calculations(subject string) item {
	out := item{id: "calculations"}
	for _, k := range s.Kinds {
		i := slices.IndexFunc(s.Calculations[subject], func(c app.Calculation) bool { return c.Kind == k.Name })
		if i < 0 {
			continue
		}
		c := s.Calculations[subject][i]
		one := item{id: k.Name, title: k.Title, status: tree.Ready}
		for _, l := range c.Lines {
			one.detail = append(one.detail, l.Label+" · "+l.Text)
		}
		one.detail = append(one.detail, "", "trust · "+c.Evidence, fmt.Sprintf("%d months · %s to %s · %s", c.Months, c.From, c.To, c.Data))
		out.children = append(out.children, one)
	}
	out.title = fmt.Sprintf("Calculations · %d done · no prediction uses them", len(out.children))
	if failed := s.Failures[subject]; len(failed) > 0 {
		out.children = append(out.children, item{id: "failed", title: "Not possible", status: tree.Failed, detail: bullets(failed)})
	}
	if len(out.children) == 0 {
		out.detail = []string{"None yet"}
	}
	return out
}

// agents holds what agents concluded and noted, apart from what the models say. Findings are
// numbered from the oldest, so that a new one does not change which are open.
func (s State) agents(subject string) item {
	out := item{id: "agents"}
	opinions, notes := s.Opinions[subject], s.Notes[subject]
	for i, o := range opinions {
		out.children = append(out.children, item{
			id: fmt.Sprint("opinion ", len(opinions)-i), title: strings.Join([]string{o.Lean, o.Author, o.Made}, " · "), detail: []string{o.Text},
		})
	}
	for i, n := range notes {
		out.children = append(out.children, item{
			id: fmt.Sprint("note ", len(notes)-i), title: "note · " + n.Made, detail: []string{n.Text, "source · " + n.Source},
		})
	}
	out.title = fmt.Sprintf("From agents · %d · untested, no prediction uses it", len(out.children))
	return out
}
