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
	Sectors      []app.Sector // the catalog
	Analyses     map[string]app.Analysis
	Problems     map[string]string // why a company has no analysis
	Kinds        []app.Kind
	Calculations map[string][]app.Calculation
	Failures     map[string][]string // calculations that could not be done last time
	Notes        map[string][]app.Note
	Opinions     map[string][]app.Opinion // newest first
	Agents       map[string]Agent         // how the agent that the user started is doing
	Evidence     app.Evidence
	Review       app.Review
	Status       app.Status
	Problem      string                  // the last one, in full
	Busy         map[string]bool         // subjects being worked on
	Downloads    map[string]app.Progress // of the sources being updated now
}

// Agent is how an agent's work on a stock is going. The zero value is nothing to tell.
type Agent struct {
	Doing   string // what it does now; empty if it is not running
	Problem string // why the last run failed, if it did
}

// The ids of the views, with which every path begins.
const (
	Stocks   = "stocks"
	Catalog  = "catalog"
	Past     = "past"
	Evidence = "evidence"
	Data     = "data"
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
	return Outline{[]item{s.stocks(), s.catalog(), s.past(), s.evidence(), s.data()}}
}

// View is a part of the outline that shows on its own.
type View struct {
	ID, Title string
	Nodes     []tree.Node
}

// Views returns the parts, in the order to show them.
func (o Outline) Views() []View {
	var out []View
	for _, i := range o.items {
		out = append(out, View{i.id, i.title, nodes(i.children)})
	}
	return out
}

func nodes(items []item) []tree.Node {
	var out []tree.Node
	for _, i := range items {
		out = append(out, tree.Branch(i.id, i.title, nodes(i.children)...).With(i.status, i.notes...))
	}
	return out
}

// Detail returns the title of the item at a path and everything known about it. That of a
// view says why it is empty.
func (o Outline) Detail(path tree.Path) (title, text string) {
	found, items := item{}, o.items
	for _, id := range path {
		i := slices.IndexFunc(items, func(i item) bool { return i.id == id })
		if i < 0 {
			return "", ""
		}
		found, items = items[i], items[i].children
	}
	return found.title, strings.Join(found.detail, "\n")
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

// Stock returns the path to a stock that was added.
func Stock(ticker string) tree.Path { return tree.Path{Stocks, ticker} }

// Start returns the view to show first: the user's stocks or, without any, the catalog.
func (s State) Start() tree.Path {
	if len(s.Companies) > 0 {
		return tree.Path{Stocks}
	}
	return tree.Path{Catalog}
}

// Subject returns the ticker of the added stock that a path is about, also in the catalog.
func (s State) Subject(p tree.Path) (string, bool) {
	if c, ok := s.Candidate(p); ok {
		return c.Ticker, s.Has(c.Ticker)
	}
	if len(p) == 2 && p[0] == Stocks {
		return p[1], true
	}
	return "", false
}
