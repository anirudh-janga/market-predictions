package app_test

import (
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

func TestBrowseGroupsEachCompanyOnce(t *testing.T) {
	t.Parallel()
	sectors, err := service(t, open(t), evidence.Report{}, exchange{}, newClock()).Browse()
	if err != nil || len(sectors) == 0 || sectors[0].Name != "Technology" {
		t.Fatalf("got %v, %v", sectors, err)
	}
	groups, companies := map[string]bool{}, map[string]bool{}
	for _, s := range sectors {
		for _, g := range s.Groups {
			if groups[s.Name+g.Name] || len(g.Companies) == 0 {
				t.Errorf("%s · %s comes twice or is empty", s.Name, g.Name)
			}
			groups[s.Name+g.Name] = true
			for _, c := range g.Companies {
				if companies[c.Ticker] || c.CIK == "" || c.About == "" {
					t.Errorf("%+v comes twice or is incomplete", c)
				}
				companies[c.Ticker] = true
			}
		}
	}
}
