package outline_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/anirudh-janga/market-predictions/internal/agents"
	"github.com/anirudh-janga/market-predictions/internal/app"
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
		Notes: map[string][]app.Note{app.USMarket: {{Text: "Rates rose.\nAgain.", Source: "https://example.com", Made: "2026-06-30"}}},
		Evidence: app.Evidence{Tested: 2, Findings: []app.Finding{
			{Finding: evidence.Finding{Study: "risk", Model: "garch", Years: 1}, Grade: "D", GradeText: "not supported"},
			{Finding: evidence.Finding{Study: "risk", Model: "garch", Years: 3}, Grade: "D", GradeText: "not supported"},
		}},
		Review:  app.Review{Waiting: 1, Judged: 1, Items: []app.Result{{Ticker: "EXM", Made: "2024-01-01", Outlook: app.Outlook{Years: 1}, Due: "2025-01-01", Growth: &growth, Inside: &inside}, {Ticker: "EXM", Due: "2027-01-01"}}},
		Sources: []app.Refreshed{{Dataset: "Shiller", Added: 3}, {Dataset: "EXM prices", Error: "no answer"}},
		Busy:    map[string]bool{"NEW": true},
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
	got := screen(outline.Build(state()), tree.Path{"companies"}, tree.Path{"companies", "EXM"}, tree.Path{"companies", "EXM", "reasons"},
		tree.Path{"companies", "EXM", "calculations"}, tree.Path{"evidence"}, tree.Path{"data"})
	for _, want := range []string{
		"▾ ● EXM · Example Corp", "$12.50 · neutral · $2.5 billion", "5 years · -10.0% to +20.0% a year",
		"● value · for", "evidence D/C", "● Average return", "○ Chaos and memory", "Calculations · 1 of 2",
		"✗ BAD · Bad Corp", "◐ NEW · New Corp",
		"Evidence · 0 of 2 supported", "✗ garch · risk", "Past forecasts · 1 waiting", "✗ EXM prices", "1 of 2 sources updated",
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
		"companies":                          "● EXM · Example Corp\n  $12.50",
		"companies/EXM":                      "bearish",
		"companies/BAD":                      "no prices",
		"companies/NEW":                      "Not analysed yet",
		"companies/EXM/outlook/5":            "Range · -10.0% to +20.0% a year",
		"companies/EXM/reasons/value":        "3 years · C · weak",
		"companies/EXM/caveats":              "Cannot say\n· time to fair value",
		"companies/EXM/calculations/returns": "Trust · describes the past",
		"companies/EXM/calculations/chaos":   "press r",
		"us-market/notes/1":                  "Again.\n\nSource · https://example.com",
		"evidence/garch/3":                   "Not run on the held-back data",
		"past/EXM/2024-01-01 1":              "Price growth · +3.0% a year",
		"data/EXM prices":                    "no answer",
	} {
		if title, text := o.Detail(strings.Split(path, "/")); title == "" || !strings.Contains(text, want) {
			t.Errorf("%s shows %q and\n%s\nwant %q", path, title, text, want)
		}
	}
	if title, text := o.Detail(tree.Path{"companies", "GONE"}); title != "" || text != "" {
		t.Errorf("an item that is gone shows %q, %q", title, text)
	}
}

func TestCandidate(t *testing.T) {
	s := state()
	s.Sectors = []app.Sector{{Name: "Technology", Groups: []app.Group{{Name: "Chips", Companies: []app.Candidate{
		{Company: app.Company{Ticker: "EXM", Name: "Example"}}, {Company: app.Company{Ticker: "CHP", Name: "Chip Maker"}},
	}}}}}
	got := screen(outline.Build(s), tree.Path{"browse"}, tree.Path{"browse", "Technology"}, tree.Path{"browse", "Technology", "Chips"})
	for _, want := range []string{"▾ Technology · 1 of 2 followed", "▾ Chips · 1 of 2 followed", "● EXM · Example", "○ CHP · Chip Maker"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tree lacks %q:\n%s", want, got)
		}
	}
	for path, want := range map[string]string{
		"browse/Technology/Chips/CHP": "CHP", "browse/Technology/Chips": "", "browse/Technology/Software/CHP": "", "companies/EXM/notes/1": "",
	} {
		if c, ok := s.Candidate(strings.Split(path, "/")); c.Ticker != want || ok != (want != "") {
			t.Errorf("%s is %q, %v; want %q", path, c.Ticker, ok, want)
		}
	}
}

func TestFind(t *testing.T) {
	o := outline.Build(state())
	first, ok := o.Find(nil, "GARCH")
	if !ok || !slices.Equal(first, tree.Path{"evidence", "garch"}) {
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
	for path, want := range map[string][2]string{
		"companies":                          {},
		"companies/EXM/calculations/returns": {"EXM", "returns"},
		"us-market/calculations":             {app.USMarket, ""},
		"evidence/garch":                     {},
		"agents/OpenCode/daily-refresh":      {},
	} {
		p := strings.Split(path, "/")
		subject, _ := outline.Subject(p)
		kind, _ := outline.Kind(p)
		if got := [2]string{subject, kind}; got != want {
			t.Errorf("%s is about %q, want %q", path, got, want)
		}
	}
}

func TestAForecastKeepsItsPlace(t *testing.T) {
	forecast := func(ticker, made string) app.Result {
		return app.Result{Ticker: ticker, Made: made, Due: made + " later", Outlook: app.Outlook{Years: 1}}
	}
	path := tree.Path{"past", "EXM", "2026-06-30 1"}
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
		if got := screen(outline.Build(s), tree.Path{"companies", "EXM", "reasons"}); !strings.Contains(got, want+" value") {
			t.Errorf("grades %s: want the sign %s in\n%s", grades, want, got)
		}
	}
}

func TestEverySkillOfThePluginIsOffered(t *testing.T) {
	s := state()
	s.Agents = []outline.Agent{{Name: "OpenCode"}}
	o := outline.Build(s)
	for _, skill := range agents.Skills() {
		shared, own := tree.Path{"agents", "OpenCode", skill}, tree.Path{"companies", "EXM", "agents", "OpenCode", skill}
		a, _ := o.Detail(shared)
		b, _ := o.Detail(own)
		if a == "" && b == "" {
			t.Errorf("no item starts %s", skill)
		}
	}
	job, ok := outline.AgentJob(tree.Path{"companies", "EXM", "agents", "OpenCode", "analyse-company"})
	if want := (outline.Job{Agent: "OpenCode", Skill: "analyse-company", Ticker: "EXM"}); !ok || job != want {
		t.Errorf("got %+v, want %+v", job, want)
	}
}
