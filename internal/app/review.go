package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/chance"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/verdict"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Comparison sets followed companies side by side.
type Comparison struct {
	Notice    string     `json:"notice"`
	Basis     string     `json:"ordered_by"`
	Companies []Analysis `json:"companies"`
	Failed    []Failure  `json:"failed"`
}

// comparisonBasis says what the order of a comparison means.
const comparisonBasis = "chance of a gain over a quarter; no model has shown skill at picking companies, so this only ranks companies by how steady their shares have been"

// Failure says why a company could not be analysed.
type Failure struct {
	Ticker string `json:"ticker"`
	Reason string `json:"reason"`
}

// Compare analyses the given companies, or all that are followed, and orders them by the
// chance of a gain over a quarter. It keeps the forecasts for review.
func (s forecasts) Compare(ctx context.Context, tickers ...string) (Comparison, error) {
	return s.compare(ctx, true, tickers)
}

// Preview is Compare without keeping the forecasts.
func (s forecasts) Preview(ctx context.Context, tickers ...string) (Comparison, error) {
	return s.compare(ctx, false, tickers)
}

func (s forecasts) compare(ctx context.Context, keep bool, tickers []string) (Comparison, error) {
	out := Comparison{Notice: Notice, Basis: comparisonBasis}
	if len(tickers) == 0 {
		listings, err := s.store.Companies(ctx)
		if err != nil {
			return Comparison{}, err
		}
		for _, l := range listings {
			tickers = append(tickers, l.Ticker().String())
		}
	}
	b, err := s.background(ctx)
	if err != nil {
		return Comparison{}, err
	}
	for _, name := range tickers {
		a, err := s.analyseNamed(ctx, name, b, keep)
		if err != nil {
			out.Failed = append(out.Failed, Failure{name, err.Error()})
			continue
		}
		out.Companies = append(out.Companies, a)
	}
	slices.SortStableFunc(out.Companies, func(a, b Analysis) int {
		x, y := a.Outlooks[len(a.Outlooks)-1].Gains, b.Outlooks[len(b.Outlooks)-1].Gains
		return cmp.Compare(y, x)
	})
	return out, nil
}

func (s forecasts) analyseNamed(ctx context.Context, name string, b background, keep bool) (Analysis, error) {
	t, err := domain.NewTicker(name)
	if err != nil {
		return Analysis{}, err
	}
	return s.analyse(ctx, t, b, keep)
}

// Evidence sums up what the studies found.
type Evidence struct {
	Notice      string    `json:"notice"`
	Summary     string    `json:"summary"`
	Tested      int       `json:"tests"`
	Supported   int       `json:"supported"`
	DataThrough string    `json:"data_through"`
	Findings    []Finding `json:"findings"`
	Structure   string    `json:"nonlinear_structure"`
}

// Finding is a study's result with its grade.
type Finding struct {
	evidence.Finding
	Horizon   string `json:"horizon"`
	Grade     string `json:"grade"`
	GradeText string `json:"evidence"`
}

// Evidence returns the results of every model tested, failures included.
func (s forecasts) Evidence() Evidence {
	out := Evidence{Notice: Notice, DataThrough: s.evidence.DataThrough, Structure: "not tested"}
	for _, f := range s.evidence.Findings {
		g := f.Grade()
		out.Tested++
		if g.Weight() > 0 {
			out.Supported++
		}
		out.Findings = append(out.Findings, Finding{f, horizonOf(f), g.Letter(), g.String()})
	}
	out.Summary = fmt.Sprintf("%d of %d tests support a model.", out.Supported, out.Tested)
	if !slices.ContainsFunc(s.evidence.Findings, predictsReturns) {
		out.Summary += " No model here has been shown to predict returns up to a quarter ahead."
	}
	if slices.ContainsFunc(s.evidence.Findings, predictsMovement) {
		out.Summary += " Recent movements have been shown to predict how much a price moves, not which way."
	}
	if n := s.evidence.Nonlinear; n != nil {
		out.Structure = fmt.Sprintf("none found beyond linear correlation (p = %.3f)", n.PValue)
		if n.Detected() {
			out.Structure = fmt.Sprintf("found, which changing volatility can also cause (p = %.3f)", n.PValue)
		}
	}
	return out
}

func predictsReturns(f evidence.Finding) bool {
	return f.Study != evidence.StudyVolatility && f.Grade().Weight() > 0
}

func predictsMovement(f evidence.Finding) bool {
	return f.Study == evidence.StudyVolatility && f.Grade().Weight() > 0
}

// horizonOf puts the length of a test into words.
func horizonOf(f evidence.Finding) string {
	h, err := domain.ParseHorizon(f.Months)
	if err != nil {
		return fmt.Sprintf("%d months", f.Months)
	}
	return h.String()
}

// Review compares past forecasts with what happened.
type Review struct {
	Notice  string   `json:"notice"`
	Note    string   `json:"note"`
	Judged  int      `json:"judged"`
	Gained  int      `json:"gained"` // of those judged
	Inside  int      `json:"inside_range"`
	Waiting int      `json:"waiting"`
	NoPrice int      `json:"due_without_price"` // often a company that failed or was bought
	Scores  []Score  `json:"scores"`
	Items   []Result `json:"forecasts"`
	Views   []View   `json:"agent_opinions"`
}

// View says what prices did in the quarter after the opinions of agents with one lean.
type View struct {
	Lean    string   `json:"lean"`
	Waiting int      `json:"waiting"`
	Judged  int      `json:"judged"`
	NoPrice int      `json:"due_without_price"`
	Gained  *float64 `json:"share_that_gained,omitempty"`
	Growth  *float64 `json:"average_growth,omitempty"`
}

// Score says how the judged forecasts made with one method did, beside ranges that follow from
// the average movement alone, for the same shares and days. Scores are in units of return and
// reward ranges that are both narrow and right; lower is better.
type Score struct {
	Horizon     string  `json:"horizon"`
	Version     string  `json:"version"`
	Method      string  `json:"method"`
	Judged      int     `json:"judged"`
	Inside      float64 `json:"share_inside_range"`
	Score       float64 `json:"range_score"`
	PlainInside float64 `json:"share_inside_plain_average_range"`
	PlainScore  float64 `json:"plain_average_range_score"`
	Chances     []Kept  `json:"chances"`
}

// Kept compares how often something was said to happen, on average, with how often it did.
type Kept struct {
	Event string  `json:"event"`
	Said  float64 `json:"chance_given"`
	Came  float64 `json:"share_that_happened"`
}

// Result is one forecast and, once due, its outcome.
type Result struct {
	Ticker  string   `json:"ticker"`
	Made    string   `json:"made"`
	Due     string   `json:"due"`
	Outlook Outlook  `json:"forecast"`
	Version string   `json:"version"`
	Method  string   `json:"method"`
	Status  string   `json:"status"`
	Growth  *float64 `json:"price_growth,omitempty"` // over the whole horizon, once due
	Inside  *bool    `json:"inside_range,omitempty"`
}

// Waiting reports whether the forecast's time has not come.
func (r Result) Waiting() bool { return r.Status == statusWaiting }

// What Result.Status can be.
const (
	statusWaiting = "waiting"
	statusJudged  = "judged"
	statusNoPrice = "due, but there is no price"
)

// Review returns every forecast kept, judged if its time has come.
func (s forecasts) Review(ctx context.Context) (Review, error) {
	forecasts, err := s.store.Forecasts(ctx)
	if err != nil {
		return Review{}, err
	}
	out := Review{
		Notice: Notice,
		Note:   "Judged on the share price alone. Forecasts include dividends, which the price does not, so growth looks slightly low. Forecasts due without a price are often of companies that failed: leaving them out would flatter the record.",
	}
	var tallies verdict.Tallies
	prices := s.pricesOfDue()
	for _, f := range forecasts {
		known, err := prices.of(ctx, f.Ticker(), f.Due())
		if err != nil {
			return Review{}, err
		}
		v := verdict.On(f, known, s.clock.today())
		tallies.Add(f, v)
		out.add(f, v)
	}
	for _, t := range tallies.All() {
		out.Scores = append(out.Scores, score(t))
	}
	out.Views, err = s.views(ctx, prices)
	return out, err
}

// views settles the opinions of agents.
func (s forecasts) views(ctx context.Context, prices duePrices) ([]View, error) {
	opinions, err := s.store.AllOpinions(ctx)
	if err != nil {
		return nil, err
	}
	record := verdict.NewOpinions()
	for _, o := range opinions {
		known, err := prices.of(ctx, o.Ticker(), o.Due())
		if err != nil {
			return nil, err
		}
		record.Add(o, known, s.clock.today())
	}
	var out []View
	for _, a := range record.ByLean() {
		one := View{Lean: a.Lean(), Waiting: a.Waiting(), Judged: a.Judged(), NoPrice: a.NoPrice()}
		if gained, growth, ok := a.Outcome(); ok {
			one.Gained, one.Growth = &gained, &growth
		}
		out = append(out, one)
	}
	return out, nil
}

// record returns, for each horizon, how much prices moved after earlier forecasts, beside what
// each method had expected.
func (s forecasts) record(ctx context.Context) (map[domain.Horizon][]volatility.Settled, error) {
	made, err := s.store.Forecasts(ctx)
	if err != nil {
		return nil, err
	}
	out := map[domain.Horizon][]volatility.Settled{}
	prices := s.pricesOfDue()
	for _, f := range made {
		known, err := prices.of(ctx, f.Ticker(), f.Due())
		if err != nil {
			return nil, err
		}
		if one, ok := verdict.Settle(f, known, s.clock.today()); ok {
			out[f.Horizon()] = append(out[f.Horizon()], one)
		}
	}
	return out, nil
}

// duePrices loads the prices that settle forecasts. It keeps them, as there can be thousands of
// forecasts for a company.
type duePrices struct {
	store forecastStore
	today domain.Date
	kept  map[domain.Ticker][]domain.Quote
}

func (s forecasts) pricesOfDue() duePrices {
	return duePrices{s.store, s.clock.today(), map[domain.Ticker][]domain.Quote{}}
}

// of returns the prices of a share known today, or none before the due day.
func (p duePrices) of(ctx context.Context, t domain.Ticker, due domain.Date) ([]domain.Quote, error) {
	if p.today.Before(due) {
		return nil, nil
	}
	if known, ok := p.kept[t]; ok {
		return known, nil
	}
	known, err := p.store.Quotes(ctx, t, p.today)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	p.kept[t] = known
	return known, nil
}

func score(t verdict.Tally) Score {
	inside, plainInside := t.Inside()
	own, plain := t.Score()
	out := Score{t.Horizon.String(), t.Version, t.Method, t.Judged(), inside, own, plainInside, plain, nil}
	for _, k := range t.Chances() {
		out.Chances = append(out.Chances, Kept{k.Event().String(), k.Said(), k.Came()})
	}
	return out
}

func (r *Review) add(f domain.Forecast, v verdict.Verdict) {
	out := Result{Ticker: f.Ticker().String(), Made: f.Made().String(), Due: f.Due().String(), Version: f.Version(), Method: f.Method(), Outlook: outlook(f)}
	switch v.State() {
	case verdict.Judged:
		growth, _ := v.Growth()
		inside := v.Inside()
		out.Status, out.Growth, out.Inside = statusJudged, &growth, &inside
		r.Judged++
		if chance.Gain.Came(growth) {
			r.Gained++
		}
		if inside {
			r.Inside++
		}
	case verdict.NoPrice:
		out.Status = statusNoPrice
		r.NoPrice++
	default:
		out.Status = statusWaiting
		r.Waiting++
	}
	r.Items = append(r.Items, out)
}
