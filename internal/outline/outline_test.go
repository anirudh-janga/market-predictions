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
	growth, gained := 0.03, 0.6
	return outline.State{
		Companies: []app.Company{{Ticker: "EXM", Name: "Example Corp"}, {Ticker: "BAD", Name: "Bad Corp"}, {Ticker: "NEW", Name: "New Corp"}},
		Analyses: map[string]app.Analysis{"EXM": {
			Price: 12.5, MarketValue: 2.5e9, Direction: "No model here has shown that it can tell",
			Outlooks: []app.Outlook{{Horizon: "1 month", Gains: 0.51}, {Horizon: "3 months", Low: -0.1, High: 0.2, Gains: 0.55, BigGain: 0.25, BigLoss: 0.15, Width: "how much the price moved lately"}},
			Caveats:  []string{"mind this"}, Unknown: []string{"time to fair value"},
		}},
		Problems: map[string]string{"BAD": "analyse BAD: no prices"},
		Kinds:    []app.Kind{{Name: "returns", Title: "Average return"}, {Name: "simulation", Title: "Simulated paths"}},
		Calculations: map[string][]app.Calculation{"EXM": {{
			Kind: "returns", Evidence: "describes the past", Lines: []app.Line{{Label: "Average", Text: "7.5% a year"}},
		}}},
		Failures: map[string][]string{"EXM": {"simulation: too few prices"}},
		Notes:    map[string][]app.Note{app.USMarket: {{Text: "Rates rose.\nAgain.", Source: "https://example.com", Made: "2026-06-30"}}},
		Opinions: map[string][]app.Opinion{"EXM": {{Lean: "bearish", Author: "claude-code", Made: "2026-06-30", Text: "Debt is rising.", Current: true}, {Lean: "bullish"}}},
		Evidence: app.Evidence{Tested: 2, Findings: []app.Finding{
			{Finding: evidence.Finding{Study: "risk", Model: "garch", Months: 1}, Horizon: "1 month", Grade: "D", GradeText: "not supported"},
			{Finding: evidence.Finding{Study: "risk", Model: "garch", Months: 3}, Horizon: "3 months", Grade: "D", GradeText: "not supported"},
		}},
		Review: app.Review{Views: []app.View{{Lean: "bullish", Judged: 5, Waiting: 2, Gained: &gained, Growth: &growth}, {Lean: "bearish", NoPrice: 1}}, Waiting: 1, Judged: 1, Scores: []app.Score{{Horizon: "1 month", Version: "3", Method: "three-windows", Judged: 9, Score: 0.2, PlainScore: 0.25, Chances: []app.Kept{{Event: "gain", Said: 0.56, Came: 0.44}}}}, Items: []app.Result{{Ticker: "EXM", Made: "2024-01-01", Outlook: app.Outlook{Horizon: "1 month"}, Due: "2025-01-01", Growth: &growth}, {Ticker: "EXM", Due: "2027-01-01"}}},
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

// screen draws a view with the branches at the paths open.
func screen(o outline.Outline, view string, open ...tree.Path) string {
	views := o.Views()
	i := slices.IndexFunc(views, func(v outline.View) bool { return v.ID == view })
	m := tree.Model{}.SetSize(70, 60).SetNodes(views[i].Nodes...)
	for _, p := range open {
		m = m.Reveal(append(slices.Clone(p), "-"))
	}
	return ansi.Strip(m.View())
}

func TestViews(t *testing.T) {
	s := state()
	s.Problem = "it broke\nbadly"
	o := outline.Build(s)
	var titles []string
	for _, v := range o.Views() {
		titles = append(titles, v.Title)
	}
	if want := []string{"My stocks", "Catalog", "Past forecasts", "Evidence", "Data"}; !slices.Equal(titles, want) {
		t.Errorf("the views are %q, want %q", titles, want)
	}
	if got := o.Views(); got[0].Badge != (outline.Badge{Count: 3}) || got[1].Badge != (outline.Badge{}) || got[4].Badge != (outline.Badge{Count: 2, Alarm: true}) {
		t.Errorf("the badges are %v, %v and %v", got[0].Badge, got[1].Badge, got[4].Badge)
	}
	for view, wanted := range map[string][]string{
		outline.Stocks: {
			"● EXM · Example Corp", "bearish · an agent's view of 2026-06-30, untested", "$12.50 · $2.5 billion",
			"✗ BAD · Bad Corp", "no prediction · enter shows why", "◐ NEW · New Corp", "being analysed",
		},
		outline.Evidence: {"US market", "Summary · 0 of 2 tests support a model", "✗ garch · risk"},
		outline.Past:     {"1 waiting · 1 judged", "▸ EXM"},
		outline.Data:     {"✗ Problem", "it broke", "✗ EXM prices", "○ NEW prices"},
	} {
		got := screen(o, view)
		for _, want := range wanted {
			if !strings.Contains(got, want) {
				t.Errorf("%s lacks %q:\n%s", view, want, got)
			}
		}
	}
}

// inside draws what the item at a path holds, with its parents.
func inside(s outline.State, path string) string {
	p := tree.Path(strings.Split(path, "/"))
	return screen(outline.Build(s), p[0], p[1:])
}

func TestWhatItemsHold(t *testing.T) {
	for path, wanted := range map[string][]string{
		"stocks/EXM": {
			"55% chance of a gain · 45% of a loss", "25% to gain over 10% · 15% to lose over 10%", "Chance to beat the market", "All chances are for the 3 months from now", "No model here has shown", "▸ Fair value",
			"Risk · beta", "▸ Calculations · 1 done", "▸ From agents · 2 · untested", "▸ ✗ Data · 1 failed", "▸ Limits",
		},
		"stocks/EXM/fair value":            {"No model fits this company."},
		"stocks/EXM/calculations":          {"▸ ● Average return", "▸ ✗ Not possible"},
		"stocks/EXM/calculations/returns":  {"Average · 7.5% a year", "trust · describes the past"},
		"stocks/EXM/calculations/failed":   {"· simulation: too few prices"},
		"stocks/EXM/agents/opinion 2":      {"▾ bearish · claude-code · 2026-06-30", "Debt is rising."},
		"stocks/EXM/data":                  {"✗ EXM prices · failed on 2026-06-30", "no answer"},
		"stocks/EXM/limits":                {"· mind this", "Cannot say", "· time to fair value"},
		"stocks/BAD":                       {"analyse BAD: no prices", "i imports prices from a file", "▸ From agents · none yet"},
		"stocks/BAD/agents":                {"g starts one"},
		"stocks/NEW":                       {"Not analysed yet"},
		"evidence/us-market/agents/note 1": {"Rates rose.", "Again.", "source · https://example.com"},
		"evidence/garch/3 months":          {"Not run on the held-back data"},
		"past/EXM/2024-01-01 1 month":      {"made 2024-01-01", "chance of a gain", "Price growth · +3.0%"},
		"past/scores":                      {"1 month · three-windows · version 3 · 9 judged", "error 20.0 · plain average on the same forecasts 25.0", "gain · said 56% · happened 44%"},
		"past/views":                       {"bullish · 5 judged · 60% gained · +3.0% on average · 2 waiting", "bearish · 0 judged · 0 waiting · 1 due without a price"},
		"data/EXM prices":                  {"no answer", "Last updated · 2026-06-18"},
		"data/Shiller":                     {"Updated · 2026-06-30"},
		"data/NEW prices":                  {"Not downloaded yet"},
	} {
		got := inside(state(), path)
		for _, want := range wanted {
			if !strings.Contains(got, want) {
				t.Errorf("%s lacks %q:\n%s", path, want, got)
			}
		}
	}
}

// The range is kept for scoring, but people found it of no use.
func TestTheRangeIsNotShown(t *testing.T) {
	for _, path := range []string{"stocks/EXM", "past/EXM/2024-01-01 1 month"} {
		if got := inside(state(), path); strings.Contains(got, "-10.0%") || strings.Contains(strings.ToLower(got), "range") {
			t.Errorf("%s shows the range:\n%s", path, got)
		}
	}
}

func TestAStockShowsOneWord(t *testing.T) {
	old := app.Opinion{Lean: "bullish", Made: "2026-01-02"}
	for name, c := range map[string]struct {
		opinions []app.Opinion
		want     string
	}{
		"no agent yet":  {nil, "neutral · no agent has looked yet"},
		"out of date":   {[]app.Opinion{old}, "neutral · the agent's view of 2026-01-02 is out of date"},
		"newest counts": {[]app.Opinion{{Lean: "bearish", Made: "2026-06-30", Current: true}, old}, "bearish · an agent's view of 2026-06-30, untested"},
	} {
		s := state()
		s.Opinions = map[string][]app.Opinion{"EXM": c.opinions}
		got := screen(outline.Build(s), outline.Stocks)
		if !strings.Contains(got, c.want) || strings.Contains(got, "chance of") {
			t.Errorf("%s: want %q and no chances in\n%s", name, c.want, got)
		}
	}
}

func TestAgentAtWork(t *testing.T) {
	s := state()
	s.Agents = map[string]outline.Agent{"EXM": {Doing: "reading"}, "BAD": {Problem: "not signed in"}}
	if got := inside(s, "stocks/EXM"); !strings.Contains(got, "◐ EXM") || !strings.Contains(got, "agent · reading") {
		t.Errorf("a working agent does not show:\n%s", got)
	}
	if got := inside(s, "stocks/BAD"); !strings.Contains(got, "agent · did not finish") || !strings.Contains(got, "not signed in") {
		t.Errorf("the reason why an agent failed does not show:\n%s", got)
	}
}

func TestStart(t *testing.T) {
	s := state()
	if got := s.Start(); !slices.Equal(got, tree.Path{"stocks"}) {
		t.Errorf("with stocks it starts at %v", got)
	}
	s.Companies = nil
	if got := s.Start(); !slices.Equal(got, tree.Path{"catalog"}) {
		t.Errorf("without stocks it starts at %v", got)
	}
}

func TestCandidate(t *testing.T) {
	s := state()
	s.Sectors = []app.Sector{{Name: "Technology", Groups: []app.Group{{Name: "Chips", Companies: []app.Candidate{
		{Company: app.Company{Ticker: "EXM", Name: "Example"}}, {Company: app.Company{Ticker: "CHP", Name: "Chip Maker"}},
	}}}}}
	got := screen(outline.Build(s), "catalog", tree.Path{"Technology · Chips"})
	for _, want := range []string{"▾ Chips · 1 of 2 added", "● EXM · Example", "○ CHP · Chip Maker"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tree lacks %q:\n%s", want, got)
		}
	}
	for path, want := range map[string]string{
		"catalog/Technology · Chips/CHP": "CHP", "catalog/Technology · Chips": "", "catalog/Technology · Chips/GONE": "", "stocks/EXM": "",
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
	s := state()
	s.Sectors = []app.Sector{{Name: "T", Groups: []app.Group{{Name: "C", Companies: []app.Candidate{{Company: app.Company{Ticker: "EXM"}}, {Company: app.Company{Ticker: "CHP"}}}}}}}
	for path, want := range map[string]string{
		"stocks": "", "stocks/BAD": "BAD", "stocks/BAD/data": "BAD", "catalog/T · C/EXM": "EXM", "evidence": "",
	} {
		if got, ok := s.Subject(strings.Split(path, "/")); got != want || ok != (want != "") {
			t.Errorf("%s is about %q, %v; want %q", path, got, ok, want)
		}
	}
	if _, added := s.Subject(tree.Path{"catalog", "T · C", "CHP"}); added {
		t.Error("a company of the catalog counts as added")
	}
}

func TestAForecastKeepsItsPlace(t *testing.T) {
	forecast := func(ticker, made string) app.Result {
		return app.Result{Ticker: ticker, Made: made, Due: made + " later", Outlook: app.Outlook{Horizon: "1 month"}}
	}
	for _, items := range [][]app.Result{
		{forecast("EXM", "2026-06-30")},
		{forecast("EXM", "2026-06-01"), forecast("AAA", "2026-06-30"), forecast("EXM", "2026-06-30"), forecast("EXM", "2026-06-30")},
	} {
		text := inside(outline.State{Review: app.Review{Items: items}}, "past/EXM/2026-06-30 1 month")
		if _, after, open := strings.Cut(text, "▾ ○ 1 month · due 2026-06-30 later"); !open || !strings.Contains(after, "Said") {
			t.Errorf("with %d forecasts it shows\n%s", len(items), text)
		}
	}
}

func TestHealth(t *testing.T) {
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
		var facts []string
		for _, f := range (outline.State{Status: app.Status{Data: c.data, Worker: c.worker}}).Health() {
			facts = append(facts, strings.TrimSpace(f.Status.String()+" "+f.Text))
		}
		if got := strings.Join(facts, " · "); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}
