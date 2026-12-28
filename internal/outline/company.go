package outline

import (
	"fmt"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func (s State) stocks() item {
	out := item{id: Stocks, title: fmt.Sprintf("My stocks · %d", len(s.Companies))}
	if len(s.Companies) == 0 {
		out.detail = []string{"No stocks yet. Choose one in the catalog and press enter: it is analysed and appears here."}
	}
	for _, c := range s.Companies {
		out.children = append(out.children, s.stock(c))
	}
	return out
}

// stock is a company with its prediction in short. Its details are the whole analysis.
func (s State) stock(c app.Company) item {
	out := item{id: c.Ticker, title: c.Ticker + " · " + c.Name, status: tree.Empty, notes: []string{"not analysed yet"}}
	a, known := s.Analyses[c.Ticker]
	problem := s.Problems[c.Ticker]
	switch {
	case known:
		o := a.Outlooks[len(a.Outlooks)-1]
		lean, _, _ := strings.Cut(a.Lean.Summary, ":")
		out.status = tree.Ready
		out.notes = []string{
			fmt.Sprintf("$%.2f · %s · %s", a.Price, lean, present.Dollars(a.MarketValue)),
			fmt.Sprintf("%s · %s to %s a year · %s chance of a gain", years(o.Years), present.Percent(o.Low), present.Percent(o.High), present.Chance(o.Gains)),
		}
		out.detail = page(s.run(c.Ticker), s.token(), prediction(a), reasons(a), fairValue(a), risk(a), s.calculations(c.Ticker), s.research(c.Ticker), s.sources(c), limits(a))
	default:
		if problem != "" {
			out.status, out.notes = tree.Failed, []string{"no prediction · enter shows why"}
		}
		out.detail = page(s.run(c.Ticker), s.token(), missing(problem), s.sources(c), s.research(c.Ticker))
	}
	if all := s.Opinions[c.Ticker]; len(all) > 0 {
		out.notes = append(out.notes, "agent · "+all[0].Lean+" · untested")
	}
	if doing := s.Agents[c.Ticker].Doing; doing != "" {
		out.status = tree.Working
		out.notes = append(out.notes, "agent · "+doing)
	}
	if s.Busy[c.Ticker] {
		out.status = tree.Working
		if !known {
			out.notes[0] = "being analysed"
		}
	}
	return out
}

// token says how to make price downloads possible, until that is done.
func (s State) token() section {
	if s.Status.Needs == "" {
		return section{}
	}
	return section{"To do once", []string{s.Status.Needs, "", "Then press t and paste it. Every stock is analysed by itself from then on."}}
}

func missing(problem string) section {
	if problem == "" {
		return section{"Prediction", []string{"Not analysed yet · press r"}}
	}
	return section{"No prediction", []string{problem, "", "r tries again · i imports prices from a file"}}
}

func prediction(a app.Analysis) section {
	const columns = "%-8s %-17s %-7s %-15s %s"
	out := section{"Prediction", []string{
		fmt.Sprintf("$%.2f on %s · all shares %s", a.Price, a.PriceDay, present.Dollars(a.MarketValue)), "",
		fmt.Sprintf(columns, "after", "likely range", "middle", "chance of gain", "beats market"),
	}}
	for _, o := range a.Outlooks {
		out.lines = append(out.lines, fmt.Sprintf(columns, years(o.Years), present.Percent(o.Low)+" to "+present.Percent(o.High),
			present.Percent(o.Return), present.Chance(o.Gains), present.Chance(o.BeatsMarket)))
	}
	return section{out.heading, append(out.lines, "",
		"Yearly returns after inflation, with dividends. The likely range is meant to hold "+present.Chance(a.Outlooks[0].Level)+" of the time.", "",
		"bearish "+present.Meter(a.Lean.Supported, 15)+" bullish", a.Lean.Summary,
		fmt.Sprintf("Counting unproven models alike: %+.2f, from -1 to +1", a.Lean.Suggested), "",
		"Record · "+a.Record)}
}

func reasons(a app.Analysis) section {
	out := section{heading: "What the models say"}
	for _, r := range a.Reasons {
		status, grades := tree.Empty, make([]string, len(r.Grades))
		for i, g := range r.Grades {
			status = better(status, gradeStatus(g.Grade))
			grades[i] = g.Text
		}
		if len(slices.Compact(slices.Clone(grades))) == 1 {
			grades = grades[:1]
		} else {
			for i, g := range r.Grades {
				grades[i] = years(g.Years) + " " + g.Text
			}
		}
		out.lines = append(out.lines,
			fmt.Sprintf("%s %s · %s · evidence: %s", status, r.Model, r.Side, strings.Join(grades, ", ")), "  "+r.Finding,
			fmt.Sprintf("  claims %s in the first year beyond the market", present.Percent(r.Effect)))
	}
	return out
}

func fairValue(a app.Analysis) section {
	f := a.FairValue
	out := section{heading: "Fair value · " + f.Evidence}
	for _, e := range f.Estimates {
		out.lines = append(out.lines, fmt.Sprintf("%s · $%.2f · %s from the price", e.Model, e.Price, present.Percent(e.Gap)))
	}
	if len(f.Estimates) == 0 {
		out.lines = []string{"No model fits this company."}
	}
	if f.Agreement != nil {
		out.lines = append(out.lines, "Agreement between models · "+present.Chance(*f.Agreement))
	}
	if f.HalfwayYears != nil {
		out.lines = append(out.lines, fmt.Sprintf("Half of a gap has closed in about %.1f years", *f.HalfwayYears))
	}
	return out
}

func risk(a app.Analysis) section {
	return section{"Risk", []string{fmt.Sprintf("beta %.2f · moves %s a year", a.Risk.Beta, present.Chance(a.Risk.Own))}}
}

func limits(a app.Analysis) section {
	out := section{"Limits", bullets(a.Caveats)}
	if len(a.Unknown) > 0 {
		out.lines = slices.Concat(out.lines, []string{"", "Cannot say"}, bullets(a.Unknown))
	}
	return out
}

// sources says how the last download for a company went.
func (s State) sources(c app.Company) section {
	out := section{heading: "Data"}
	for _, r := range s.Status.Sources {
		if r.Ticker == c.Ticker {
			out.lines = append(out.lines, lastDownload(r)...)
		}
	}
	return section{out.heading, append(out.lines, "SEC number · "+c.CIK)}
}

func lastDownload(r app.Source) []string {
	switch {
	case r.Tried == "":
		return []string{tree.Empty.String() + " " + r.Dataset + " · not downloaded yet"}
	case r.Error == "":
		return []string{tree.Ready.String() + " " + r.Dataset + " · updated " + r.Updated}
	default:
		return []string{tree.Failed.String() + " " + r.Dataset + " · failed on " + r.Tried, "  " + r.Error}
	}
}

func bullets(all []string) []string {
	out := make([]string, len(all))
	for i, text := range all {
		out[i] = "· " + text
	}
	return out
}

func years(n int) string {
	if n == 1 {
		return "1 year"
	}
	return fmt.Sprintf("%d years", n)
}
