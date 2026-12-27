package outline

import (
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func (s State) catalog() item {
	out := item{id: Catalog, title: "Catalog", notes: []string{"well-known companies · enter adds one and analyses it"}}
	for _, sector := range s.Sectors {
		one, added, total := item{id: sector.Name}, 0, 0
		for _, g := range sector.Groups {
			group, n := s.group(g)
			one.children = append(one.children, group)
			added, total = added+n, total+len(g.Companies)
		}
		one.title = addedOf(sector.Name, added, total)
		out.children = append(out.children, one)
	}
	return out
}

// group also returns how many of its companies were added.
func (s State) group(g app.Group) (item, int) {
	out, added := item{id: g.Name}, 0
	for _, c := range g.Companies {
		one := item{id: c.Ticker, title: c.Ticker + " · " + c.Name + " · " + c.About, status: tree.Empty}
		if s.Has(c.Ticker) {
			added++
			one.status = tree.Ready
		}
		if s.Busy[c.Ticker] {
			one.status = tree.Working
		}
		out.children = append(out.children, one)
	}
	out.title = addedOf(g.Name, added, len(g.Companies))
	return out, added
}

func addedOf(name string, added, total int) string {
	return fmt.Sprintf("%s · %d of %d added", name, added, total)
}

// Has reports whether a stock was added.
func (s State) Has(ticker string) bool {
	return slices.ContainsFunc(s.Companies, func(c app.Company) bool { return c.Ticker == ticker })
}

// Listed returns the company with a ticker, if the catalog has it.
func (s State) Listed(ticker string) (app.Candidate, bool) {
	for _, sector := range s.Sectors {
		for _, g := range sector.Groups {
			if i := slices.IndexFunc(g.Companies, func(c app.Candidate) bool { return c.Ticker == ticker }); i >= 0 {
				return g.Companies[i], true
			}
		}
	}
	return app.Candidate{}, false
}

// Candidate returns the company in the catalog that a path leads to, if it leads to one.
func (s State) Candidate(p tree.Path) (app.Candidate, bool) {
	if len(p) != 4 || p[0] != Catalog {
		return app.Candidate{}, false
	}
	return s.Listed(p[3])
}
