package outline

import (
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

func (s State) stocks() item {
	out := item{id: Stocks, title: "My stocks", badge: Badge{Count: len(s.Companies)}}
	if len(s.Companies) == 0 {
		out.detail = []string{"No stocks yet. Choose one in the catalog and press enter: it is analysed and appears here."}
	}
	for _, c := range s.Companies {
		out.children = append(out.children, s.stock(c))
	}
	return out
}

// stock is a company with its prediction in short. It opens to the prediction in full, and
// below that the parts of the analysis, each to be opened in turn.
func (s State) stock(c app.Company) item {
	out := item{id: c.Ticker, title: c.Ticker + " · " + c.Name, status: tree.Empty, notes: []string{"not analysed yet"}}
	a, known := s.Analyses[c.Ticker]
	problem := s.Problems[c.Ticker]
	switch {
	case known:
		out.status = tree.Ready
		out.notes = []string{
			view(s.Opinions[c.Ticker]),
			fmt.Sprintf("$%.2f · %s", a.Price, present.Dollars(a.MarketValue)),
		}
		out.detail = slices.Concat(s.toDo(), prediction(a))
		out.children = []item{fairValue(a), risk(a), s.calculations(c.Ticker), s.research(c.Ticker), s.sources(c), limits(a)}
	default:
		if problem != "" {
			out.status, out.notes = tree.Failed, []string{"no prediction · enter shows why"}
		}
		out.detail = slices.Concat(s.toDo(), missing(problem))
		out.children = []item{s.research(c.Ticker), s.sources(c)}
	}
	switch agent := s.Agents[c.Ticker]; {
	case agent.Doing != "":
		out.status = tree.Working
		out.notes = append(out.notes, "agent · "+agent.Doing)
	case agent.Problem != "":
		out.notes = append(out.notes, "agent · did not finish")
		out.detail = slices.Concat([]string{"The last agent did not finish · g tries again", agent.Problem, ""}, out.detail)
	}
	if s.Busy[c.Ticker] {
		out.status = tree.Working
		if !known {
			out.notes[0] = "being analysed"
		}
	}
	return out
}

// toDo says how to make price downloads possible, until that is done.
func (s State) toDo() []string {
	if s.Status.Needs == "" {
		return nil
	}
	return []string{"To do once · " + s.Status.Needs, "Then press t and paste it. Every stock is analysed by itself from then on.", ""}
}

func missing(problem string) []string {
	if problem == "" {
		return []string{"Not analysed yet · press r"}
	}
	return []string{problem, "", "r tries again · i imports prices from a file"}
}

// view says in one word what the latest agent thinks of a stock. The word never follows from the
// chances, because no method here predicts which way a price goes.
func view(newestFirst []app.Opinion) string {
	switch {
	case len(newestFirst) == 0:
		return "neutral · no agent has looked yet, g starts one"
	case !newestFirst[0].Current:
		return "neutral · the agent's view of " + newestFirst[0].Made + " is out of date, g asks again"
	default:
		return newestFirst[0].Lean + " · an agent's view of " + newestFirst[0].Made + ", untested"
	}
}

// prediction shows the outlook furthest ahead, the one people ask for. Shorter ones are kept to
// learn sooner how the methods do.
func prediction(a app.Analysis) []string {
	o := a.Outlooks[len(a.Outlooks)-1]
	return []string{
		"", o.Horizon + " · " + chances(o), bigMoves(o),
		"Chance to beat the market · " + present.Chance(o.BeatsMarket), "",
		"All chances are for the " + o.Horizon + " from now, with dividends and before inflation.",
		"The chances come from " + o.Width + ".", "",
		a.Direction, "Record · " + a.Record, "Price of " + a.PriceDay,
	}
}

// chances puts those of a gain and of a loss in one line.
func chances(o app.Outlook) string {
	return present.Chance(o.Gains) + " chance of a gain · " + present.Chance(1-o.Gains) + " of a loss"
}

// bigMoves puts the chances of large moves in one line.
func bigMoves(o app.Outlook) string {
	return present.Chance(o.BigGain) + " to gain over 10% · " + present.Chance(o.BigLoss) + " to lose over 10%"
}

func fairValue(a app.Analysis) item {
	f := a.FairValue
	out := item{id: "fair value", title: "Fair value · " + f.Evidence}
	for _, e := range f.Estimates {
		out.detail = append(out.detail, fmt.Sprintf("%s · $%.2f · %s from the price", e.Model, e.Price, present.Percent(e.Gap)))
	}
	if len(f.Estimates) == 0 {
		out.detail = []string{"No model fits this company."}
	}
	if f.Agreement != nil {
		out.detail = append(out.detail, "Agreement between models · "+present.Chance(*f.Agreement))
	}
	if f.HalfwayYears != nil {
		out.detail = append(out.detail, fmt.Sprintf("Half of a gap has closed in about %.1f years", *f.HalfwayYears))
	}
	return out
}

func risk(a app.Analysis) item {
	return item{id: "risk", title: fmt.Sprintf("Risk · beta %.2f · moves %s a year", a.Risk.Beta, present.Chance(a.Risk.Own))}
}

func limits(a app.Analysis) item {
	out := item{id: "limits", title: "Limits", detail: bullets(a.Caveats)}
	if len(a.Unknown) > 0 {
		out.detail = slices.Concat(out.detail, []string{"", "Cannot say"}, bullets(a.Unknown))
	}
	return out
}

// research is what agents found out about a stock, or how to have one do so.
func (s State) research(ticker string) item {
	out := s.agents(ticker)
	if len(out.children) == 0 {
		out.title, out.detail = "From agents · none yet", []string{"g starts one, which uses your own Claude account"}
	}
	return out
}

// sources says how the last download for a company went.
func (s State) sources(c app.Company) item {
	out, failed := item{id: "data", title: "Data"}, 0
	for _, r := range s.Status.Sources {
		if r.Ticker != c.Ticker {
			continue
		}
		out.detail = append(out.detail, lastDownload(r)...)
		if r.Error != "" {
			failed++
		}
	}
	if failed > 0 {
		out.title, out.status = fmt.Sprintf("Data · %d failed", failed), tree.Failed
	}
	out.detail = append(out.detail, "SEC number · "+c.CIK)
	return out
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
