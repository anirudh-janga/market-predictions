package outline

import (
	"fmt"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func (s State) companies() item {
	out := item{id: Companies, title: fmt.Sprintf("Companies · %d", len(s.Companies))}
	if len(s.Companies) == 0 {
		out.status, out.notes = tree.Empty, []string{"none yet · see Browse companies"}
	}
	for _, c := range s.Companies {
		out.children = append(out.children, s.company(c))
		out.detail = append(out.detail, s.compared(c)...)
	}
	if len(s.Companies) > 0 {
		out.detail = append(out.detail, "The order says nothing about prospects.", "", "r keeps a forecast of every company for review")
	}
	return out
}

// compared returns a company's lines in the comparison of all of them.
func (s State) compared(c app.Company) []string {
	a, known := s.Analyses[c.Ticker]
	if !known {
		why, _, _ := strings.Cut(s.Problems[c.Ticker], "\n")
		if why == "" {
			why = "not analysed yet"
		}
		return []string{c.Ticker + " · no forecast", "  " + why, ""}
	}
	o := a.Outlooks[len(a.Outlooks)-1]
	return []string{
		fmt.Sprintf("%s · $%.2f · lean %+.2f · counting unproven models %+.2f", c.Ticker, a.Price, a.Lean.Supported, a.Lean.Suggested),
		fmt.Sprintf("  %s · %s to %s a year · middle %s", years(o.Years), present.Percent(o.Low), present.Percent(o.High), present.Percent(o.Return)),
		fmt.Sprintf("  chance of a gain %s · of beating the market %s", present.Chance(o.Gains), present.Chance(o.BeatsMarket)), "",
	}
}

func (s State) company(c app.Company) item {
	out := item{id: c.Ticker, title: c.Ticker + " · " + c.Name}
	a, known := s.Analyses[c.Ticker]
	switch {
	case s.Busy[c.Ticker]:
		out.status = tree.Working
	case known:
		out.status = tree.Ready
	case s.Problems[c.Ticker] != "":
		out.status = tree.Failed
	default:
		out.status = tree.Empty
	}
	if known {
		o := a.Outlooks[len(a.Outlooks)-1]
		lean, _, _ := strings.Cut(a.Lean.Summary, ":")
		out.notes = []string{
			fmt.Sprintf("$%.2f · %s · %s", a.Price, lean, present.Dollars(a.MarketValue)),
			fmt.Sprintf("%d years · %s to %s a year", o.Years, present.Percent(o.Low), present.Percent(o.High)),
		}
		out.detail = append(overview(a), "SEC number · "+c.CIK)
		out.children = append(out.children, outlook(a), reasons(a), fairValue(a), caveats(a))
	} else if problem := s.Problems[c.Ticker]; problem != "" {
		out.notes, out.detail = []string{"no forecast"}, []string{"No forecast", problem, "", "u updates all data · i imports prices from a file"}
	} else {
		out.detail = []string{"SEC number · " + c.CIK, "", "Not analysed yet."}
	}
	if all := s.Opinions[c.Ticker]; len(all) > 0 {
		out.notes = append(out.notes, "agent · "+all[0].Lean+" · untested")
		out.detail = append(out.detail, "", "Opinion of an agent · "+opinionTitle(all[0])+" · untested")
	}
	out.children = append(out.children, s.calculations(c.Ticker), s.notes(c.Ticker), s.opinions(c.Ticker))
	return out
}

// opinions lists what agents concluded, apart from what the models say.
func (s State) opinions(ticker string) item {
	kept := s.Opinions[ticker]
	out := item{id: Opinions, title: fmt.Sprintf("Opinions of agents · %d", len(kept))}
	if len(kept) == 0 {
		out.detail = []string{"An agent that researches the company leaves its opinion here. No forecast uses it."}
	}
	for i, o := range kept {
		out.children = append(out.children, item{
			id: fmt.Sprint(len(kept) - i), title: opinionTitle(o), // counted from the end, as notes are
			detail: []string{o.Text, "", "Untested. No forecast uses it."},
		})
	}
	return out
}

func opinionTitle(o app.Opinion) string { return o.Lean + " · " + o.Author + " · " + o.Made }

func overview(a app.Analysis) []string {
	lines := []string{
		fmt.Sprintf("$%.2f on %s · all shares %s", a.Price, a.PriceDay, present.Dollars(a.MarketValue)),
		"bearish " + present.Meter(a.Lean.Supported, 15) + " bullish",
		a.Lean.Summary,
		fmt.Sprintf("Counting unproven models alike: %+.2f", a.Lean.Suggested),
		"",
		"Yearly return after inflation, with dividends",
	}
	for _, o := range a.Outlooks {
		lines = append(lines, fmt.Sprintf("%s · %s to %s · %s sure", years(o.Years), present.Percent(o.Low), present.Percent(o.High), present.Chance(o.Level)))
	}
	return append(lines, "", fmt.Sprintf("Risk · beta %.2f · moves %s a year", a.Risk.Beta, present.Chance(a.Risk.Own)), "Record · "+a.Record)
}

func outlook(a app.Analysis) item {
	out := item{id: "outlook", title: "Outlook"}
	for _, o := range a.Outlooks {
		width := present.Percent(o.Low) + " to " + present.Percent(o.High) + " a year"
		out.children = append(out.children, item{
			id: fmt.Sprint(o.Years), title: years(o.Years) + " · " + width,
			detail: []string{
				"Yearly return after inflation, with dividends", "",
				"Range · " + width,
				"Chance of the range · " + present.Chance(o.Level),
				"Middle · " + present.Percent(o.Return),
				"Chance of a gain · " + present.Chance(o.Gains),
				"Chance of beating the market · " + present.Chance(o.BeatsMarket), "",
				a.Lean.Summary,
			},
		})
	}
	return out
}

func reasons(a app.Analysis) item {
	out := item{id: "reasons", title: fmt.Sprintf("Reasons · %d", len(a.Reasons))}
	for _, r := range a.Reasons {
		letters, status := make([]string, len(r.Grades)), tree.Empty
		detail := []string{
			r.Finding, "",
			"The model claims · " + r.Side,
			fmt.Sprintf("Claimed effect · %s in the first year beyond the market", present.Percent(r.Effect)), "",
			"Evidence that the claim holds",
		}
		for i, g := range r.Grades {
			letters[i] = g.Grade
			status = better(status, gradeStatus(g.Grade))
			detail = append(detail, fmt.Sprintf("%s · %s · %s", years(g.Years), g.Grade, g.Text))
		}
		out.children = append(out.children, item{
			id: r.Model, title: fmt.Sprintf("%s · %s", r.Model, r.Side), status: status,
			notes: []string{"evidence " + strings.Join(letters, "/")}, detail: detail,
		})
	}
	return out
}

func fairValue(a app.Analysis) item {
	f := a.FairValue
	out := item{id: "value", title: "Fair value · " + f.Evidence}
	for _, e := range f.Estimates {
		out.detail = append(out.detail, fmt.Sprintf("%s · $%.2f · %s from the price", e.Model, e.Price, present.Percent(e.Gap)))
	}
	if len(f.Estimates) == 0 {
		out.detail = []string{"No model fits this company."}
	}
	if f.Agreement != nil {
		out.detail = append(out.detail, "", "Agreement between models · "+present.Chance(*f.Agreement))
	}
	if f.HalfwayYears != nil {
		out.detail = append(out.detail, fmt.Sprintf("Half of a gap has closed in about %.1f years", *f.HalfwayYears))
	}
	return out
}

func caveats(a app.Analysis) item {
	out := item{id: "caveats", title: "Limits"}
	out.detail = append(out.detail, "Keep in mind")
	out.detail = append(out.detail, bullets(a.Caveats)...)
	if len(a.Unknown) > 0 {
		out.detail = append(out.detail, "", "Cannot say")
		out.detail = append(out.detail, bullets(a.Unknown)...)
	}
	return out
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
