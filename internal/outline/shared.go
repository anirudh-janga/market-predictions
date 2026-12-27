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
	out := item{id: Market, title: "US market", children: []item{s.calculations(Market), s.notes(Market)}}
	if s.Busy[Market] {
		out.status = tree.Working
	}
	return out
}

func (s State) calculations(subject string) item {
	kept := s.Calculations[subject]
	out := item{id: Calculations, title: fmt.Sprintf("Calculations · %d of %d", len(kept), len(s.Kinds))}
	for _, k := range s.Kinds {
		one := item{id: k.Name, title: k.Title, status: tree.Empty, detail: []string{k.About, "", "Not run yet · press r"}}
		if i := slices.IndexFunc(kept, func(c app.Calculation) bool { return c.Kind == k.Name }); i >= 0 {
			one.status, one.detail = tree.Ready, calculation(k, kept[i])
		}
		out.children = append(out.children, one)
	}
	return out
}

func calculation(k app.Kind, c app.Calculation) []string {
	var lines []string
	for _, l := range c.Lines {
		lines = append(lines, l.Label+" · "+l.Text)
	}
	return append(lines, "", "Trust · "+c.Evidence, "", k.About,
		fmt.Sprintf("%d months · %s to %s · %s", c.Months, c.From, c.To, c.Data), "Calculated · "+c.Made)
}

func (s State) notes(subject string) item {
	kept := s.Notes[subject]
	out := item{id: Notes, title: fmt.Sprintf("Notes · %d", len(kept))}
	if len(kept) == 0 {
		out.detail = []string{"What agents find in filings and news appears here, with its source."}
	}
	for i, n := range kept {
		first, _, _ := strings.Cut(n.Text, "\n")
		out.children = append(out.children, item{
			id: fmt.Sprint(len(kept) - i), title: first, notes: []string{n.Made}, // the newest is first, so the count from the end stays
			detail: []string{n.Text, "", "Source · " + n.Source, "Noted · " + n.Made, "", "Not checked by this program. No forecast uses it."},
		})
	}
	return out
}

func (s State) evidence() item {
	e := s.Evidence
	out := item{
		id: Evidence, title: fmt.Sprintf("Evidence · %d of %d supported", e.Supported, e.Tested),
		detail: []string{e.Summary, "", "Nonlinear structure in market returns · " + e.Structure, "", "Data through · " + e.DataThrough},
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
		id: fmt.Sprint(f.Years), title: fmt.Sprintf("%s · %s · %s", years(f.Years), f.Grade, f.GradeText), status: gradeStatus(f.Grade),
		detail: slices.Concat(
			[]string{before},
			since,
			[]string{"", "R² is the share of the baseline's squared error that the model removed. Below zero is worse than the baseline."},
		),
	}
}

func (s State) past() item {
	r := s.Review
	out := item{
		id: Past, title: fmt.Sprintf("Past forecasts · %d waiting", r.Waiting),
		notes: []string{fmt.Sprintf("%d judged · %d inside their range", r.Judged, r.Inside)},
	}
	if r.NoPrice > 0 {
		out.notes = append(out.notes, fmt.Sprintf("%d due without a price", r.NoPrice))
	}
	for _, f := range r.Items {
		i := slices.IndexFunc(out.children, func(i item) bool { return i.id == f.Ticker })
		if i < 0 {
			i = len(out.children)
			out.children = append(out.children, item{id: f.Ticker, title: f.Ticker})
		}
		one := forecast(f, r.Note)
		// Forecasts of the same day and years differ only in the version of the models, whose
		// newest comes last. Another day's forecast must not change this one's id.
		one.id = fmt.Sprintf("%s %d", f.Made, f.Outlook.Years)
		for slices.ContainsFunc(out.children[i].children, func(i item) bool { return i.id == one.id }) {
			one.id += "+"
		}
		out.children[i].children = append(out.children[i].children, one)
	}
	return out
}

func forecast(f app.Result, note string) item {
	out := item{
		title: fmt.Sprintf("%s · due %s", years(f.Outlook.Years), f.Due), status: tree.Empty, notes: []string{"made " + f.Made + " · " + f.Status},
		detail: []string{
			"Made · " + f.Made, "Due · " + f.Due,
			"Range · " + present.Percent(f.Outlook.Low) + " to " + present.Percent(f.Outlook.High) + " a year", "Status · " + f.Status,
		},
	}
	if f.Growth != nil && f.Inside != nil {
		out.status = map[bool]tree.Status{true: tree.Ready, false: tree.Failed}[*f.Inside]
		out.detail = append(out.detail, "Price growth · "+present.Percent(*f.Growth)+" a year", "", note)
	}
	return out
}

func (s State) data() item {
	out := item{id: Data, title: "Data", detail: []string{"Press u to update research data, accounts and prices."}}
	for _, r := range s.Status.Sources {
		out.children = append(out.children, source(r))
	}
	if d := s.Status.Data; d.Untried < d.Sources {
		out.status, out.detail = freshness(d), nil
		out.notes = []string{fmt.Sprintf("%d of %d sources updated", d.Sources-d.Failed-d.Untried, d.Sources)}
	}
	if s.Busy[Data] {
		out.status = tree.Working
	}
	return out
}

func source(r app.Source) item {
	switch {
	case r.Tried == "":
		return item{id: r.Dataset, title: r.Dataset, status: tree.Empty, detail: []string{"No update known · press u"}}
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

func freshness(f app.Freshness) tree.Status {
	if f.Failed > 0 {
		return tree.Failed
	}
	return tree.Ready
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
