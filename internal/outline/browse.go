package outline

import (
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// catalog lists the groups of all sectors, to have few levels to open.
func (s State) catalog() item {
	out := item{id: Catalog, title: "Catalog"}
	for _, sector := range s.Sectors {
		for _, g := range sector.Groups {
			out.children = append(out.children, s.group(groupID(sector, g), g))
		}
	}
	return out
}

func groupID(s app.Sector, g app.Group) string { return s.Name + " · " + g.Name }

func (s State) group(id string, g app.Group) item {
	out, added := item{id: id}, 0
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
	out.title = fmt.Sprintf("%s · %d of %d added", g.Name, added, len(g.Companies))
	return out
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
	if len(p) != 3 || p[0] != Catalog {
		return app.Candidate{}, false
	}
	return s.Listed(p[2])
}
