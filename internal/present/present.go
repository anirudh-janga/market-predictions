// Package present lays out results as plain text, for the terminal front ends.
package present

import (
	"fmt"
	"math"
	"strings"
	"text/tabwriter"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

// Percent writes a fraction as a percentage with its sign.
func Percent(x float64) string { return fmt.Sprintf("%+.1f%%", 100*x) }

// Chance writes a probability in whole percent.
func Chance(p float64) string { return fmt.Sprintf("%.0f%%", 100*p) }

// Dollars writes a large amount in millions, billions or trillions.
func Dollars(usd float64) string {
	for _, unit := range []struct {
		size float64
		name string
	}{{1e12, "trillion"}, {1e9, "billion"}, {1e6, "million"}} {
		if usd >= unit.size {
			return fmt.Sprintf("$%.1f %s", usd/unit.size, unit.name)
		}
	}
	return fmt.Sprintf("$%.0f", usd)
}

// Meter draws a lean from -1 to +1 on a line of the given width.
func Meter(lean float64, width int) string {
	width = max(width, 3)
	at := int(math.Round((min(max(lean, -1), 1) + 1) / 2 * float64(width-1)))
	return strings.Repeat("─", at) + "●" + strings.Repeat("─", width-1-at)
}

// page collects sections of text.
type page struct{ strings.Builder }

func (p *page) line(format string, args ...any) {
	_, _ = fmt.Fprintf(p, format+"\n", args...) // writing to memory cannot fail
}

// table writes rows with aligned columns.
func (p *page) table(rows [][]string) {
	w := tabwriter.NewWriter(p, 0, 0, 3, ' ', 0)
	for _, row := range rows {
		_, _ = fmt.Fprintln(w, "  "+strings.Join(row, "\t"))
	}
	_ = w.Flush() // writing to memory cannot fail
}

func (p *page) list(title string, items []string) {
	if len(items) == 0 {
		return
	}
	p.line("\n%s", title)
	for _, i := range items {
		p.line("  - %s", i)
	}
}

// Analysis lays out one company.
func Analysis(a app.Analysis) string {
	var p page
	p.line("%s\n", a.Notice)
	p.line("%s (%s)", a.Company.Name, a.Company.Ticker)
	p.line("$%.2f on %s, all shares %s\n", a.Price, a.PriceDay, Dollars(a.MarketValue))
	p.line("bearish %s bullish", Meter(a.Lean.Supported, 21))
	p.line("%s", a.Lean.Summary)
	p.line("Counting unproven models alike, the lean would be %+.2f.", a.Lean.Suggested)
	p.line("\nYearly return after inflation, with dividends")
	p.table(outlooks(a.Outlooks))
	p.line("\nWhat the models say, with their evidence at 1/3/5 years (A strong to D not supported)")
	p.table(reasons(a.Reasons))
	p.fairValue(a.FairValue)
	p.line("\nRisk: beta %.2f, own volatility %s a year", a.Risk.Beta, Chance(a.Risk.Own))
	p.list("Cannot say", a.Unknown)
	p.list("Keep in mind", a.Caveats)
	p.line("\nRecord: %s.", a.Record)
	return p.String()
}

func outlooks(all []app.Outlook) [][]string {
	rows := [][]string{{"YEARS", "MIDDLING", "RANGE", "CHANCE OF RANGE", "OF A GAIN", "OF BEATING THE MARKET"}}
	for _, o := range all {
		rows = append(rows, []string{
			fmt.Sprint(o.Years), Percent(o.Return), Percent(o.Low) + " to " + Percent(o.High),
			Chance(o.Level), Chance(o.Gains), Chance(o.BeatsMarket),
		})
	}
	return rows
}

func reasons(all []app.Reason) [][]string {
	var rows [][]string
	for _, r := range all {
		var grades []string
		for _, g := range r.Grades {
			grades = append(grades, g.Grade)
		}
		rows = append(rows, []string{r.Side, r.Model, strings.Join(grades, "/"), r.Finding})
	}
	return rows
}

func (p *page) fairValue(f app.FairValue) {
	p.line("\nFair value (%s)", f.Evidence)
	if len(f.Estimates) == 0 {
		p.line("  no model fits this company")
	}
	var rows [][]string
	for _, e := range f.Estimates {
		rows = append(rows, []string{e.Model, fmt.Sprintf("$%.2f", e.Price), Percent(e.Gap) + " from the price"})
	}
	p.table(rows)
	if f.Agreement != nil {
		p.line("  agreement between models: %s", Chance(*f.Agreement))
	}
	if f.HalfwayYears != nil {
		p.line("  half of a gap has closed in about %.1f years", *f.HalfwayYears)
	}
}

// Comparison lays out companies side by side.
func Comparison(c app.Comparison) string {
	var p page
	p.line("%s\n", c.Notice)
	rows := [][]string{{"TICKER", "PRICE", "LEAN", "UNPROVEN LEAN", "5-YEAR MIDDLING", "GAIN", "BEATS MARKET"}}
	for _, a := range c.Companies {
		o := a.Outlooks[len(a.Outlooks)-1]
		rows = append(rows, []string{
			a.Company.Ticker, fmt.Sprintf("$%.2f", a.Price), fmt.Sprintf("%+.2f", a.Lean.Supported),
			fmt.Sprintf("%+.2f", a.Lean.Suggested), Percent(o.Return), Chance(o.Gains), Chance(o.BeatsMarket),
		})
	}
	p.table(rows)
	p.line("\nOrdered by %s.", c.Basis)
	var failed []string
	for _, f := range c.Failed {
		failed = append(failed, f.Ticker+": "+f.Reason)
	}
	p.list("Could not analyse", failed)
	return p.String()
}

// Evidence lays out every test, failures included.
func Evidence(e app.Evidence) string {
	var p page
	p.line("%s\n", e.Notice)
	p.line("%s", e.Summary)
	p.line("Nonlinear structure in market returns: %s.\n", e.Structure)
	rows := [][]string{{"MODEL", "YEARS", "GRADE", "R² TO 2006", "R² SINCE", "MEANING"}}
	for _, f := range e.Findings {
		since := "not run"
		if f.Holdout != nil {
			since = Percent(f.Holdout.RSquared)
		}
		rows = append(rows, []string{f.Model, fmt.Sprint(f.Years), f.Grade, Percent(f.Development.RSquared), since, f.GradeText})
	}
	p.table(rows)
	p.line("\nR² is the share of the baseline's squared error a model removed. Below zero is worse than the baseline.")
	return p.String()
}

// Review lays out past forecasts.
func Review(r app.Review) string {
	var p page
	p.line("%s\n", r.Notice)
	p.line("%d judged, %d of them inside their range. %d waiting. %d due without a price.", r.Judged, r.Inside, r.Waiting, r.NoPrice)
	if len(r.Items) == 0 {
		return p.String()
	}
	p.line("")
	rows := [][]string{{"TICKER", "MADE", "DUE", "RANGE", "PRICE GROWTH", "STATUS"}}
	for _, i := range r.Items {
		growth, status := "-", i.Status
		if i.Growth != nil && i.Inside != nil {
			growth = Percent(*i.Growth)
			status = map[bool]string{true: "inside", false: "outside"}[*i.Inside]
		}
		rows = append(rows, []string{i.Ticker, i.Made, i.Due, Percent(i.Outlook.Low) + " to " + Percent(i.Outlook.High), growth, status})
	}
	p.table(rows)
	p.line("\n%s", r.Note)
	return p.String()
}

// Companies lays out those followed.
func Companies(all []app.Company) string {
	if len(all) == 0 {
		return "No companies are followed yet.\n"
	}
	var p page
	rows := [][]string{{"TICKER", "SEC NUMBER", "NAME"}}
	for _, c := range all {
		rows = append(rows, []string{c.Ticker, c.CIK, c.Name})
	}
	p.table(rows)
	return p.String()
}

// Refreshed lays out what a refresh did.
func Refreshed(all []app.Refreshed) string {
	var p page
	rows := [][]string{{"SOURCE", "NEW OR CHANGED", "PROBLEM"}}
	for _, r := range all {
		rows = append(rows, []string{r.Dataset, fmt.Sprint(r.Added), r.Error})
	}
	p.table(rows)
	return p.String()
}
