package catalogue_test

import (
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/catalogue"
)

const header = "sector,group,ticker,cik,name,about\n"

func TestPublished(t *testing.T) {
	all, err := catalogue.Published()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range all {
		if e.Sector() == "Technology" && e.Listing().Ticker().String() == "AAPL" {
			return
		}
	}
	t.Errorf("Apple is not among the %d companies", len(all))
}

func TestRead(t *testing.T) {
	const good = "Technology,Chips,exm,42,Example,Makes examples\n"
	all, err := catalogue.Read(strings.NewReader(header + good))
	if err != nil || len(all) != 1 {
		t.Fatalf("got %v, %v", all, err)
	}
	e := all[0]
	if l := e.Listing(); e.Group() != "Chips" || e.About() != "Makes examples" || l.Ticker().String() != "EXM" || l.CIK().String() != "0000000042" || l.Name() != "Example" {
		t.Errorf("got %+v", e)
	}
	for name, text := range map[string]string{
		"nothing":         "",
		"a bad ticker":    header + "Technology,Chips,not one,42,Example,Makes examples\n",
		"a bad number":    header + "Technology,Chips,EXM,none,Example,Makes examples\n",
		"an empty field":  header + "Technology,,EXM,42,Example,Makes examples\n",
		"a missing field": "sector,group\nTechnology,Chips\n",
		"a ticker twice":  header + good + good,
	} {
		if all, err := catalogue.Read(strings.NewReader(text)); err == nil {
			t.Errorf("%s was accepted: %v", name, all)
		}
	}
}
