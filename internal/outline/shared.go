package outline

import (
	"fmt"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func (s State) market() item {
	out := item{id: app.USMarket, title: "US market"}
	for _, part := range []item{s.calculations(app.USMarket), s.agents(app.USMarket)} {
		if len(part.children) > 0 {
			out.children = append(out.children, part)
		}
	}
	if len(out.children) == 0 {
		out.status, out.detail = tree.Empty, []string{"Nothing calculated yet · press R"}
	}
	if s.Busy[app.USMarket] {
		out.status = tree.Working
	}
	return out
}

func (s State) evidence() item {
	e := s.Evidence
	out := item{
		id: Evidence, title: "Evidence",
		children: []item{s.market(), {
			id: "summary", title: fmt.Sprintf("Summary · %d of %d tests support a model", e.Supported, e.Tested),
			detail: []string{e.Summary, "", "Nonlinear structure in market returns · " + e.Structure, "", "Data through · " + e.DataThrough},
		}},
	}
	for _, f := range e.Findings {
		i := slices.IndexFunc(out.children, func(i item) bool { return i.id == f.Model })
		if i < 0 {
			i = len(out.children)
			out.children = append(out.children, item{id: f.Model, title: f.Model + " · " + f.Study, status: tree.Empty})
		}
		one := finding(f)
		out.children[i].status = better(out.children[i].status, one.status)
		out.children[i].children = append(out.children[i].children, one)
	}
	return out
}

func finding(f app.Finding) item {
	since := []string{"Not run on the held-back data yet"}
	if gradeStatus(f.Grade) == tree.Failed {
		since = []string{"Not run on the held-back data, because it failed before"}
	}
	if h := f.Holdout; h != nil {
		since = []string{
			fmt.Sprintf("Since 2007 · R² %s · p %.3f", present.Percent(h.RSquared), h.PValue),
			fmt.Sprintf("Separate outcomes · %d", h.Blocks),
			"In the 80% range · " + present.Chance(h.Coverage),
		}
	}
	before := "Not tested"
	if d := f.Development; d.Months > 0 {
		before = fmt.Sprintf("To 2006 · R² %s · corrected p %.3f", present.Percent(d.RSquared), d.HolmPValue)
	}
	return item{
		id: f.Horizon, title: fmt.Sprintf("%s · %s · %s", f.Horizon, f.Grade, f.GradeText), status: gradeStatus(f.Grade),
		detail: slices.Concat(
			[]string{before},
			since,
			[]string{"", "R² is the share of the baseline's squared error that the model removed. Below zero is worse than the baseline."},
		),
	}
}

func (s State) past() item {
	r := s.Review
	out := item{id: Past, title: "Past forecasts"}
	opinions, some := views(r.Views)
	if len(r.Items) == 0 && !some {
		out.detail = []string{"No forecasts yet. The first analysis of a stock each day keeps one here, which is judged when it falls due."}
		return out
	}
	summary := fmt.Sprintf("%d waiting · %d judged · %d of them gained · %d due without a price", r.Waiting, r.Judged, r.Gained, r.NoPrice)
	out.children = []item{{id: "summary", title: summary, detail: []string{r.Note}}}
	if len(r.Scores) > 0 {
		out.children = append(out.children, scores(r.Scores))
	}
	if some {
		out.children = append(out.children, opinions)
	}
	for _, f := range r.Items {
		i := slices.IndexFunc(out.children, func(i item) bool { return i.id == f.Ticker })
		if i < 0 {
			i = len(out.children)
			out.children = append(out.children, item{id: f.Ticker, title: f.Ticker})
		}
		one := forecast(f, r.Note)
		// Forecasts of the same day and horizon differ only in the version of the models, whose
		// newest comes last. Another day's forecast must not change this one's id.
		one.id = f.Made + " " + f.Outlook.Horizon
		for slices.ContainsFunc(out.children[i].children, func(i item) bool { return i.id == one.id }) {
			one.id += "+"
		}
		out.children[i].children = append(out.children[i].children, one)
	}
	return out
}

// views says what prices did after the opinions of agents. It reports false if there are none.
func views(all []app.View) (item, bool) {
	out, some := item{id: "views", title: "How the agents' views did"}, false
	for _, v := range all {
		line := fmt.Sprintf("%s · %d judged", v.Lean, v.Judged)
		if v.Gained != nil && v.Growth != nil {
			line += fmt.Sprintf(" · %s gained · %s on average", present.Chance(*v.Gained), present.Percent(*v.Growth))
		}
		line += fmt.Sprintf(" · %d waiting", v.Waiting)
		if v.NoPrice > 0 {
			line += fmt.Sprintf(" · %d due without a price", v.NoPrice)
		}
		out.detail = append(out.detail, line)
		some = some || v.Judged+v.Waiting+v.NoPrice > 0
	}
	out.detail = append(out.detail, "", "Each is judged on the price three months later. If agents can tell, stocks do better after bullish than after bearish. A gain after bullish alone proves little, because share prices tend to rise.")
	return out, some
}

// scores compares methods. Lower scores are better.
func scores(all []app.Score) item {
	out := item{id: "scores", title: "How the methods did"}
	for _, s := range all {
		out.detail = append(out.detail,
			fmt.Sprintf("%s · %s · version %s · %d judged", s.Horizon, s.Method, s.Version, s.Judged),
			fmt.Sprintf("  error %.1f · plain average on the same forecasts %.1f", 100*s.Score, 100*s.PlainScore))
		for _, k := range s.Chances {
			out.detail = append(out.detail, fmt.Sprintf("  %s · said %s · happened %s", k.Event, present.Chance(k.Said), present.Chance(k.Came)))
		}
	}
	out.detail = append(out.detail, "", "Good chances come true about as often as said. The error says how well a method judged the size of moves; lower is better. Forecasts of neighbouring days share most of their outcome, so many of them can still be little evidence.")
	return out
}

func forecast(f app.Result, note string) item {
	out := item{
		title: fmt.Sprintf("%s · due %s", f.Outlook.Horizon, f.Due), status: tree.Empty, notes: []string{"made " + f.Made + " · " + f.Status},
		detail: []string{"Said · " + chances(f.Outlook), "Said · " + bigMoves(f.Outlook), "Made with · " + f.Method + ", version " + f.Version},
	}
	if f.Growth != nil {
		out.status = tree.Ready // a single outcome proves no chance right or wrong
		out.detail = append(out.detail, "Price growth · "+present.Percent(*f.Growth), "", note)
	}
	return out
}

func (s State) data() item {
	out := item{id: Data, title: "Data"}
	if s.Problem != "" {
		first, _, _ := strings.Cut(s.Problem, "\n")
		out.children = []item{{id: "problem", title: "Problem", status: tree.Failed, notes: []string{first}, detail: []string{s.Problem}}}
	}
	for _, r := range s.Status.Sources {
		one := source(r)
		if p, now := s.Downloads[r.Dataset]; now {
			one.status, one.notes = downloading(p)
		}
		out.children = append(out.children, one)
	}
	for _, c := range out.children {
		if c.status == tree.Failed {
			out.badge = Badge{out.badge.Count + 1, true}
		}
	}
	return out
}

// downloading says how an update that has not finished is doing with a source.
func downloading(p app.Progress) (sign tree.Status, notes []string) {
	switch p {
	case app.Running:
		return tree.Working, []string{"downloading"}
	case app.Done:
		return tree.Ready, []string{"downloaded just now"}
	case app.Failed:
		return tree.Failed, []string{"failed just now"}
	default:
		return tree.Empty, []string{"waiting"}
	}
}

func source(r app.Source) item {
	switch {
	case r.Tried == "":
		return item{id: r.Dataset, title: r.Dataset, status: tree.Empty, detail: []string{"Not downloaded yet"}}
	case r.Error == "":
		return item{
			id: r.Dataset, title: fmt.Sprintf("%s · %d new", r.Dataset, r.Added), status: tree.Ready,
			detail: []string{fmt.Sprintf("%d figures are new or were revised.", r.Added), "", "Updated · " + r.Updated},
		}
	default:
		last := "Last updated · " + r.Updated
		if r.Updated == "" {
			last = "No earlier update known"
		}
		return item{id: r.Dataset, title: r.Dataset, status: tree.Failed, detail: []string{"Could not be updated on " + r.Tried, r.Error, "", last}}
	}
}

// gradeStatus shows a supported model as ready and an unsupported one as failed.
func gradeStatus(letter string) tree.Status {
	switch letter {
	case "A", "B", "C":
		return tree.Ready
	case "D":
		return tree.Failed
	default:
		return tree.Empty
	}
}

// better returns the status of a model given those of two of its tests: supported if
// either is, and otherwise failed if either is.
func better(a, b tree.Status) tree.Status {
	for _, s := range []tree.Status{tree.Ready, tree.Failed} {
		if a == s || b == s {
			return s
		}
	}
	return tree.Empty
}
