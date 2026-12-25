// Package outline arranges everything the program knows as nested items, each with a
// status, short notes and full details.
package outline

import (
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// State is what is known at a moment. Maps are by subject: a ticker or app.USMarket.
type State struct {
	Companies    []app.Company
	Analyses     map[string]app.Analysis
	Problems     map[string]string // why a company has no analysis
	Kinds        []app.Kind
	Calculations map[string][]app.Calculation
	Notes        map[string][]app.Note
	Opinions     map[string][]app.Opinion // newest first
	Evidence     app.Evidence
	Review       app.Review
	Sources      []app.Refreshed // of the last update
	Agents       []Agent
	Problem      string          // the last one, in full
	Busy         map[string]bool // subjects being worked on; Data for the update
}

// The ids of the top items.
const (
	Companies = "companies"
	Market    = app.USMarket
	Evidence  = "evidence"
	Past      = "past"
	Data      = "data"
)

// The ids of items inside a company or the market.
const (
	Calculations = "calculations"
	Notes        = "notes"
	Opinions     = "opinions"
)

// Outline is the arranged state.
type Outline struct{ items []item }

type item struct {
	id, title string
	status    tree.Status
	notes     []string
	detail    []string // paragraphs or lines
	children  []item
}

// Build arranges the state.
func Build(s State) Outline {
	items := []item{s.companies(), s.market(), s.evidence(), s.past(), s.data(), s.agents(sharedSkills())}
	if s.Problem != "" {
		first, _, _ := strings.Cut(s.Problem, "\n")
		items = append(items, item{id: "problem", title: "Problem", status: tree.Failed, notes: []string{first}, detail: []string{s.Problem}})
	}
	return Outline{items}
}

// Nodes returns the items for the tree component.
func (o Outline) Nodes() []tree.Node { return nodes(o.items) }

func nodes(items []item) []tree.Node {
	var out []tree.Node
	for _, i := range items {
		out = append(out, tree.Branch(i.id, i.title, nodes(i.children)...).With(i.status, i.notes...))
	}
	return out
}

// Detail returns the title of the item at a path and everything known about it. An item
// without details of its own lists the items inside it.
func (o Outline) Detail(path tree.Path) (title, text string) {
	found, items := item{}, o.items
	for _, id := range path {
		i := slices.IndexFunc(items, func(i item) bool { return i.id == id })
		if i < 0 {
			return "", ""
		}
		found, items = items[i], items[i].children
	}
	lines := found.detail
	if len(lines) == 0 {
		for _, c := range found.children {
			lines = append(lines, strings.TrimSpace(c.status.String()+" "+c.title))
			for _, note := range c.notes {
				lines = append(lines, "  "+note)
			}
		}
	}
	return found.title, strings.Join(lines, "\n")
}

// Find returns the next item after a path whose title contains the text, starting again
// from the top if there is none below.
func (o Outline) Find(after tree.Path, text string) (tree.Path, bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	var all, found []tree.Path
	walk(nil, o.items, func(p tree.Path, i item) {
		all = append(all, p)
		if text != "" && strings.Contains(strings.ToLower(i.title), text) {
			found = append(found, p)
		}
	})
	if len(found) == 0 {
		return nil, false
	}
	position := func(p tree.Path) int {
		return slices.IndexFunc(all, func(q tree.Path) bool { return slices.Equal(p, q) })
	}
	here := position(after)
	if i := slices.IndexFunc(found, func(p tree.Path) bool { return position(p) > here }); i >= 0 {
		return found[i], true
	}
	return found[0], true
}

func walk(parent tree.Path, items []item, visit func(tree.Path, item)) {
	for _, i := range items {
		path := append(slices.Clone(parent), i.id)
		visit(path, i)
		walk(path, i.children, visit)
	}
}

// Subject returns the company or market that a path is about.
func Subject(p tree.Path) (string, bool) {
	switch {
	case len(p) > 0 && p[0] == Market:
		return Market, true
	case len(p) > 1 && p[0] == Companies:
		return p[1], true
	default:
		return "", false
	}
}

// Kind returns the calculation that a path is about, if it is about one.
func Kind(p tree.Path) (string, bool) {
	i := slices.Index(p, Calculations)
	if i < 0 || i+1 >= len(p) {
		return "", false
	}
	return p[i+1], true
}
