package outline_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/outline"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func state() outline.State {
	growth, inside := 0.03, true
	return outline.State{
		Companies: []app.Company{{Ticker: "EXM", Name: "Example Corp"}, {Ticker: "BAD", Name: "Bad Corp"}, {Ticker: "NEW", Name: "New Corp"}},
		Analyses: map[string]app.Analysis{"EXM": {
			Price: 12.5, MarketValue: 2.5e9, Lean: app.Lean{Summary: "neutral: no model here has shown that it can tell"},
			Outlooks: []app.Outlook{{Years: 1, Low: -0.2, High: 0.3}, {Years: 5, Low: -0.1, High: 0.2}},
			Reasons:  []app.Reason{{Model: "value", Side: "for", Finding: "cheap", Grades: []app.Grade{{Years: 1, Grade: "D", Text: "not supported"}, {Years: 3, Grade: "C", Text: "weak"}}}},
			Caveats:  []string{"mind this"}, Unknown: []string{"time to fair value"},
		}},
		Problems: map[string]string{"BAD": "analyse BAD: no prices"},
		Kinds:    []app.Kind{{Name: "returns", Title: "Average return"}, {Name: "chaos", Title: "Chaos and memory"}},
		Calculations: map[string][]app.Calculation{"EXM": {{
			Kind: "returns", Evidence: "describes the past", Lines: []app.Line{{Label: "Average", Text: "7.5% a year"}},
		}}},
		Failures: map[string][]string{"EXM": {"chaos: too few prices"}},
		Notes:    map[string][]app.Note{app.USMarket: {{Text: "Rates rose.\nAgain.", Source: "https://example.com", Made: "2026-06-30"}}},
		Opinions: map[string][]app.Opinion{"EXM": {{Lean: "bearish", Author: "claude-code", Made: "2026-06-30", Text: "Debt is rising."}, {Lean: "bullish"}}},
		Evidence: app.Evidence{Tested: 2, Findings: []app.Finding{
			{Finding: evidence.Finding{Study: "risk", Model: "garch", Years: 1}, Grade: "D", GradeText: "not supported"},
			{Finding: evidence.Finding{Study: "risk", Model: "garch", Years: 3}, Grade: "D", GradeText: "not supported"},
		}},
		Review: app.Review{Waiting: 1, Judged: 1, Items: []app.Result{{Ticker: "EXM", Made: "2024-01-01", Outlook: app.Outlook{Years: 1}, Due: "2025-01-01", Growth: &growth, Inside: &inside}, {Ticker: "EXM", Due: "2027-01-01"}}},
		Status: app.Status{
			Sources: []app.Source{
				{Refreshed: app.Refreshed{Dataset: "Shiller", Added: 3}, Tried: "2026-06-30", Updated: "2026-06-30"},
				{Refreshed: app.Refreshed{Dataset: "EXM prices", Ticker: "EXM", Error: "no answer"}, Tried: "2026-06-30", Updated: "2026-06-18"},
				{Refreshed: app.Refreshed{Dataset: "NEW prices", Ticker: "NEW"}},
			},
			Data: app.Freshness{Sources: 3, Failed: 1, Untried: 1, Known: true, Days: 12},
		},
		Busy: map[string]bool{"NEW": true},
	}
}

// screen draws the tree with the branches at the paths open.
func screen(o outline.Outline, open ...tree.Path) string {
	m := tree.Model{}.SetSize(70, 60).SetNodes(o.Nodes()...)
	for _, p := range open {
		m = m.Reveal(append(slices.Clone(p), "-"))
	}
	return ansi.Strip(m.View())
}

func TestTree(t *testing.T) {
	got := screen(outline.Build(state()), tree.Path{"stocks"}, tree.Path{"more"}, tree.Path{"more", "evidence"}, tree.Path{"more", "data"})
	for _, want := range []string{
		"● EXM · Example Corp", "$12.50 · neutral · $2.5 billion", "5 years · -10.0% to +20.0% a year · 0% chance of a gain", "agent · bearish · untested",
		"✗ BAD · Bad Corp", "no prediction · enter shows why", "◐ NEW · New Corp", "being analysed",
		"Evidence · 0 of 2 supported", "✗ garch · risk", "Past forecasts · 1 waiting", "✗ EXM prices", "1 of 3 sources updated", "○ NEW prices",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the tree lacks %q", want)
		}
	}
	if t.Failed() {
		t.Log("\n" + got)
	}
}

func TestDetails(t *testing.T) {
	o := outline.Build(state())
	for path, want := range map[string]string{
		"stocks/EXM":                 "5 years  -10.0% to +20.0%  +0.0%",
		"stocks/BAD":                 "analyse BAD: no prices",
		"stocks/NEW":                 "Not analysed yet",
		"more/us-market":             "Again.\n  source · https://example.com",
		"more/evidence/garch/3":      "Not run on the held-back data",
		"more/past/EXM/2024-01-01 1": "Price growth · +3.0% a year",
		"more/data/EXM prices":       "no answer\n\nLast updated · 2026-06-18",
		"more/data/Shiller":          "Updated · 2026-06-30",
		"more/data/NEW prices":       "Not downloaded yet",
	} {
		if title, text := o.Detail(strings.Split(path, "/")); title == "" || !strings.Contains(text, want) {
			t.Errorf("%s shows %q and\n%s\nwant %q", path, title, text, want)
		}
	}
	if title, text := o.Detail(tree.Path{"stocks", "GONE"}); title != "" || text != "" {
		t.Errorf("an item that is gone shows %q, %q", title, text)
	}
}

func TestAStocksPageHasEverything(t *testing.T) {
	_, text := outline.Build(state()).Detail(outline.Stock("EXM"))
	at := 0
	for _, want := range []string{ // in this order
		"Prediction\n", "bearish", "no model here has shown", "What the models say\n  ● value · for\n    cheap", "1 year not supported · 3 years weak",
		"Fair value", "Risk", "Calculations", "Average · 7.5% a year", "trust · describes the past", "Not possible\n  · chaos: too few prices",
		"From agents · untested", "Debt is rising.", "Data\n  ✗ EXM prices", "no answer", "Limits\n  · mind this", "Cannot say\n  · time to fair value",
	} {
		i := strings.Index(text[at:], want)
		if i < 0 {
			t.Fatalf("the page lacks %q after what comes before it:\n%s", want, text)
		}
		at += i
	}
}

func TestStart(t *testing.T) {
	s := state()
	if got := s.Start(); !slices.Equal(got, tree.Path{"stocks", "EXM"}) {
		t.Errorf("with stocks it starts at %v", got)
	}
	s.Companies = nil
	s.Sectors = []app.Sector{{Name: "Technology", Groups: []app.Group{{Name: "Chips"}}}}
	if got := s.Start(); !slices.Equal(got, tree.Path{"catalog", "Technology", "Chips"}) {
		t.Errorf("without stocks it starts at %v", got)
	}
}

func TestCandidate(t *testing.T) {
	s := state()
	s.Sectors = []app.Sector{{Name: "Technology", Groups: []app.Group{{Name: "Chips", Companies: []app.Candidate{
		{Company: app.Company{Ticker: "EXM", Name: "Example"}}, {Company: app.Company{Ticker: "CHP", Name: "Chip Maker"}},
	}}}}}
	got := screen(outline.Build(s), tree.Path{"catalog"}, tree.Path{"catalog", "Technology"}, tree.Path{"catalog", "Technology", "Chips"})
	for _, want := range []string{"▾ Technology · 1 of 2 added", "▾ Chips · 1 of 2 added", "● EXM · Example", "○ CHP · Chip Maker"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tree lacks %q:\n%s", want, got)
		}
	}
	for path, want := range map[string]string{
		"catalog/Technology/Chips/CHP": "CHP", "catalog/Technology/Chips": "", "catalog/Technology/Chips/GONE": "", "stocks/EXM": "",
	} {
		if c, ok := s.Candidate(strings.Split(path, "/")); c.Ticker != want || ok != (want != "") {
			t.Errorf("%s is %q, %v; want %q", path, c.Ticker, ok, want)
		}
	}
}

func TestFind(t *testing.T) {
	o := outline.Build(state())
	first, ok := o.Find(nil, "GARCH")
	if !ok || !slices.Equal(first, tree.Path{"more", "evidence", "garch"}) {
		t.Errorf("found %v, %v", first, ok)
	}
	here := tree.Path{}
	for _, want := range []string{"EXM", "BAD", "NEW", "EXM"} { // the last is found from the top again
		here, ok = o.Find(here, "corp")
		if !ok || here[len(here)-1] != want {
			t.Errorf("found %v, want %s", here, want)
		}
	}
	for _, text := range []string{"zebra", " "} {
		if p, ok := o.Find(nil, text); ok {
			t.Errorf("%q found %v", text, p)
		}
	}
}

func TestWhatAPathIsAbout(t *testing.T) {
	s := state()
	s.Sectors = []app.Sector{{Name: "T", Groups: []app.Group{{Name: "C", Companies: []app.Candidate{{Company: app.Company{Ticker: "EXM"}}, {Company: app.Company{Ticker: "CHP"}}}}}}}
	for path, want := range map[string]string{
		"stocks": "", "stocks/BAD": "BAD", "catalog/T/C/EXM": "EXM", "more/evidence": "",
	} {
		if got, ok := s.Subject(strings.Split(path, "/")); got != want || ok != (want != "") {
			t.Errorf("%s is about %q, %v; want %q", path, got, ok, want)
		}
	}
	if _, added := s.Subject(tree.Path{"catalog", "T", "C", "CHP"}); added {
		t.Error("a company of the catalog counts as added")
	}
}

func TestAForecastKeepsItsPlace(t *testing.T) {
	forecast := func(ticker, made string) app.Result {
		return app.Result{Ticker: ticker, Made: made, Due: made + " later", Outlook: app.Outlook{Years: 1}}
	}
	path := tree.Path{"more", "past", "EXM", "2026-06-30 1"}
	for _, items := range [][]app.Result{
		{forecast("EXM", "2026-06-30")},
		{forecast("EXM", "2026-06-01"), forecast("AAA", "2026-06-30"), forecast("EXM", "2026-06-30"), forecast("EXM", "2026-06-30")},
	} {
		if _, text := outline.Build(outline.State{Review: app.Review{Items: items}}).Detail(path); !strings.Contains(text, "Due · 2026-06-30 later") {
			t.Errorf("with %d forecasts the item shows %q", len(items), text)
		}
	}
}

func TestSignOfAModel(t *testing.T) {
	for grades, want := range map[string]string{"D-D": "✗", "DD-": "✗", "---": "○", "D-C": "●"} {
		r := app.Reason{Model: "value"}
		for _, g := range grades {
			r.Grades = append(r.Grades, app.Grade{Grade: string(g)})
		}
		s := state()
		a := s.Analyses["EXM"]
		a.Reasons = []app.Reason{r}
		s.Analyses["EXM"] = a
		if _, got := outline.Build(s).Detail(outline.Stock("EXM")); !strings.Contains(got, want+" value") {
			t.Errorf("grades %s: want the sign %s in\n%s", grades, want, got)
		}
	}
}

func TestStatusLine(t *testing.T) {
	for _, c := range []struct {
		data   app.Freshness
		worker compute.State
		want   string
	}{
		{app.Freshness{Sources: 3, Untried: 3}, compute.Unstarted, "○ data not updated yet · ○ worker starts when needed"},
		{app.Freshness{Sources: 3, Known: true}, compute.Ready, "● data updated today · ● worker ready"},
		{app.Freshness{Sources: 3, Known: true, Days: 1}, compute.Busy, "● data up to 1 day old · ◐ worker busy"},
		{app.Freshness{Sources: 3, Failed: 1, Untried: 1, Known: true, Days: 12}, compute.Unavailable,
			"✗ data up to 12 days old · 1 of 3 sources failed · 1 of 3 not updated yet · ✗ worker not available"},
		{app.Freshness{Sources: 3, Failed: 3}, compute.Failed, "✗ data not updated yet · 3 of 3 sources failed · ✗ worker failed"},
	} {
		if got := (outline.State{Status: app.Status{Data: c.data, Worker: c.worker}}).StatusLine(); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}
