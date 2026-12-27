package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/verdict"
)

// Comparison sets followed companies side by side.
type Comparison struct {
	Notice    string     `json:"notice"`
	Basis     string     `json:"ordered_by"`
	Companies []Analysis `json:"companies"`
	Failed    []Failure  `json:"failed"`
}

// Failure says why a company could not be analysed.
type Failure struct {
	Ticker string `json:"ticker"`
	Reason string `json:"reason"`
}

// Compare analyses the given companies, or all that are followed, and orders them by the
// chance of a gain over five years. It keeps the forecasts for review.
func (s forecasts) Compare(ctx context.Context, tickers ...string) (Comparison, error) {
	return s.compare(ctx, true, tickers)
}

// Preview is Compare without keeping the forecasts.
func (s forecasts) Preview(ctx context.Context, tickers ...string) (Comparison, error) {
	return s.compare(ctx, false, tickers)
}

func (s forecasts) compare(ctx context.Context, keep bool, tickers []string) (Comparison, error) {
	out := Comparison{Notice: Notice, Basis: s.basis()}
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

func (s forecasts) basis() string {
	const chance = "chance of a gain over five years"
	supported := func(p premium.Premium) bool { return s.evidence.Supports(p, domain.FiveYears) }
	if !slices.ContainsFunc(premium.ForCompanies(), supported) {
		return chance + "; no model has shown skill at picking companies, so this only ranks companies by how steady their shares have been"
	}
	return chance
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
		out.Findings = append(out.Findings, Finding{f, g.Letter(), g.String()})
	}
	out.Summary = fmt.Sprintf("%d of %d tests support a model.", out.Supported, out.Tested)
	if out.Supported == 0 {
		out.Summary += " No model here has been shown to predict long-term returns or risk, including those from chaos theory and game theory."
	}
	if n := s.evidence.Nonlinear; n != nil {
		out.Structure = fmt.Sprintf("none found beyond linear correlation (p = %.3f)", n.PValue)
		if n.Detected() {
			out.Structure = fmt.Sprintf("found, which changing volatility can also cause (p = %.3f)", n.PValue)
		}
	}
	return out
}

// Review compares past forecasts with what happened.
type Review struct {
	Notice  string   `json:"notice"`
	Note    string   `json:"note"`
	Judged  int      `json:"judged"`
	Inside  int      `json:"inside_range"`
	Waiting int      `json:"waiting"`
	NoPrice int      `json:"due_without_price"` // often a company that failed or was bought
	Items   []Result `json:"forecasts"`
}

// Result is one forecast and, once due, its outcome.
type Result struct {
	Ticker  string   `json:"ticker"`
	Made    string   `json:"made"`
	Due     string   `json:"due"`
	Outlook Outlook  `json:"forecast"`
	Status  string   `json:"status"`
	Growth  *float64 `json:"price_growth,omitempty"` // yearly, once due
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
		Note:   "Judged on the share price alone. Forecasts include dividends and take off inflation, which often roughly cancel but need not. Forecasts due without a price are often of companies that failed: leaving them out would flatter the record.",
	}
	prices := map[domain.Ticker][]domain.Quote{} // there can be thousands of forecasts for a company
	for _, f := range forecasts {
		t := f.Ticker()
		if _, loaded := prices[t]; !loaded && !s.clock.today().Before(f.Due()) {
			if prices[t], err = s.store.Quotes(ctx, t, s.clock.today()); err != nil && !errors.Is(err, domain.ErrNotFound) {
				return Review{}, err
			}
		}
		out.add(f, verdict.On(f, prices[t], s.clock.today()))
	}
	return out, nil
}

func (r *Review) add(f domain.Forecast, v verdict.Verdict) {
	out := Result{Ticker: f.Ticker().String(), Made: f.Made().String(), Due: f.Due().String(), Outlook: outlook(f)}
	switch v.State() {
	case verdict.Judged:
		growth, _ := v.Growth()
		inside := v.Inside()
		out.Status, out.Growth, out.Inside = statusJudged, &growth, &inside
		r.Judged++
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
