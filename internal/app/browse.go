package app

import (
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/catalogue"
)

// Sector is a part of the economy with companies to choose from.
type Sector struct {
	Name   string  `json:"name"`
	Groups []Group `json:"groups"`
}

// Group is companies of one kind within a sector.
type Group struct {
	Name      string      `json:"name"`
	Companies []Candidate `json:"companies"`
}

// Candidate is a company that can be followed. Being listed says nothing about its prospects.
type Candidate struct {
	Company
	About string `json:"about"`
}

// Browse lists well-known companies to choose from, whether or not they are followed.
func (s companies) Browse() ([]Sector, error) {
	entries, err := catalogue.Published()
	if err != nil {
		return nil, err
	}
	var out []Sector
	for _, e := range entries {
		i := slices.IndexFunc(out, func(s Sector) bool { return s.Name == e.Sector() })
		if i < 0 {
			i = len(out)
			out = append(out, Sector{Name: e.Sector()})
		}
		out[i].add(e)
	}
	return out, nil
}

func (s *Sector) add(e catalogue.Entry) {
	i := slices.IndexFunc(s.Groups, func(g Group) bool { return g.Name == e.Group() })
	if i < 0 {
		i = len(s.Groups)
		s.Groups = append(s.Groups, Group{Name: e.Group()})
	}
	s.Groups[i].Companies = append(s.Groups[i].Companies, Candidate{describe(e.Listing()), e.About()})
}
