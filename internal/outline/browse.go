package outline

import (
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// Browse is the id of the top item that lists companies to choose from.
const Browse = "browse"

func (s State) browse() item {
	out := item{
		id: Browse, title: "Browse companies", notes: []string{"choose one and press a to follow"},
		detail: []string{
			"Well-known companies to start with. Being listed here says nothing about how they may do.", "",
			"● followed · ○ not followed", "",
			"To follow a company that is not listed, press a here and type its ticker and SEC number.",
		},
	}
	for _, sector := range s.Sectors {
		one, followed, total := item{id: sector.Name}, 0, 0
		for _, g := range sector.Groups {
			group, n := s.group(g)
			one.children = append(one.children, group)
			followed, total = followed+n, total+len(g.Companies)
		}
		one.title = followedOf(sector.Name, followed, total)
		out.children = append(out.children, one)
	}
	return out
}

// group also returns how many of its companies are followed.
func (s State) group(g app.Group) (item, int) {
	out, followed := item{id: g.Name}, 0
	for _, c := range g.Companies {
		one := item{id: c.Ticker, title: c.Ticker + " · " + c.Name, status: tree.Empty}
		next := "Press a to follow this company."
		if s.Follows(c.Ticker) {
			followed++
			one.status, next = tree.Ready, "You follow this company. Its forecast is under Companies."
		}
		one.detail = []string{c.About, "", next, "", "SEC number · " + c.CIK}
		out.children = append(out.children, one)
	}
	out.title = followedOf(g.Name, followed, len(g.Companies))
	return out, followed
}

func followedOf(name string, followed, total int) string {
	return fmt.Sprintf("%s · %d of %d followed", name, followed, total)
}

// Follows reports whether a company is followed.
func (s State) Follows(ticker string) bool {
	return slices.ContainsFunc(s.Companies, func(c app.Company) bool { return c.Ticker == ticker })
}

// Candidate returns the company to choose at a path, if there is one.
func (s State) Candidate(p tree.Path) (app.Candidate, bool) {
	if len(p) != 4 || p[0] != Browse {
		return app.Candidate{}, false
	}
	for _, sector := range s.Sectors {
		for _, g := range sector.Groups {
			i := slices.IndexFunc(g.Companies, func(c app.Candidate) bool { return c.Ticker == p[3] })
			if i >= 0 && sector.Name == p[1] && g.Name == p[2] {
				return g.Companies[i], true
			}
		}
	}
	return app.Candidate{}, false
}
