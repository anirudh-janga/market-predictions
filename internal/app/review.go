package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// Comparison sets followed companies side by side.
type Comparison struct {
	Notice    string     `json:"notice"`
	Basis     string     `json:"ordered_by"`
	Companies []Analysis `json:"companies"`
	Failed    []string   `json:"failed"`
}

// Compare analyses the given companies, or all that are followed, and orders them by the
// chance of a gain over five years.
func (s *Service) Compare(ctx context.Context, tickers ...string) (Comparison, error) {
	out := Comparison{Notice: Notice, Basis: s.basis()}
	if len(tickers) == 0 {
		followed, err := s.Companies(ctx)
		if err != nil {
			return Comparison{}, err
		}
		for _, c := range followed {
			tickers = append(tickers, c.Ticker)
		}
	}
	b, err := s.background(ctx)
	if err != nil {
		return Comparison{}, err
	}
	for _, name := range tickers {
		a, err := s.analyseNamed(ctx, name, b)
		if err != nil {
			out.Failed = append(out.Failed, err.Error())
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

func (s *Service) analyseNamed(ctx context.Context, name string, b background) (Analysis, error) {
	t, err := domain.NewTicker(name)
	if err != nil {
		return Analysis{}, err
	}
	return s.analyse(ctx, t, b)
}

func (s *Service) basis() string {
	const chance = "chance of a gain over five years"
	if s.Evidence().Supported == 0 {
		return chance + "; no model has shown skill, so this only ranks companies by how steady their shares have been"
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
func (s *Service) Evidence() Evidence {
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
	Items   []Result `json:"forecasts"`
}

// Result is one forecast and, once due, its outcome.
type Result struct {
	Ticker  string   `json:"ticker"`
	Made    string   `json:"made"`
	Due     string   `json:"due"`
	Outlook Outlook  `json:"forecast"`
	Growth  *float64 `json:"price_growth,omitempty"` // yearly, once due
	Inside  *bool    `json:"inside_range,omitempty"`
}

// maxPriceAge is how many days before the due day the price that settles a forecast may be.
const maxPriceAge = 31

// Review returns every forecast kept, judged if its time has come.
func (s *Service) Review(ctx context.Context) (Review, error) {
	forecasts, err := s.store.Forecasts(ctx)
	if err != nil {
		return Review{}, err
	}
	out := Review{
		Notice: Notice,
		Note:   "Judged on the share price alone. Forecasts include dividends and take off inflation, which often roughly cancel but need not.",
	}
	for _, f := range forecasts {
		r, err := s.judge(ctx, f)
		if err != nil {
			return Review{}, err
		}
		switch {
		case r.Inside == nil:
			out.Waiting++
		case *r.Inside:
			out.Inside++
			fallthrough
		default:
			out.Judged++
		}
		out.Items = append(out.Items, r)
	}
	return out, nil
}

// judge settles a forecast with the last price up to its due day. The price at the start
// is read again from the store, because a split since then restates it.
func (s *Service) judge(ctx context.Context, f domain.Forecast) (Result, error) {
	out := Result{Ticker: f.Ticker().String(), Made: f.Made().String(), Due: f.Due().String(), Outlook: outlook(f)}
	if f.Due().After(s.today()) {
		return out, nil
	}
	first, okFirst, err := s.priceOn(ctx, f.Ticker(), f.Made())
	if err != nil {
		return out, err
	}
	last, okLast, err := s.priceOn(ctx, f.Ticker(), f.Due())
	if err != nil || !okFirst || !okLast {
		return out, err
	}
	growth := math.Pow(last/first, 1/float64(f.Horizon().Years())) - 1
	inside := f.Range().Contains(growth)
	out.Growth, out.Inside = &growth, &inside
	return out, nil
}

// priceOn returns the last price up to a day, if there is one from the month before it.
func (s *Service) priceOn(ctx context.Context, t domain.Ticker, day domain.Date) (float64, bool, error) {
	prices, err := s.store.Quotes(ctx, t, day)
	if errors.Is(err, domain.ErrNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	q := prices[len(prices)-1]
	return q.Price().USD(), day.DaysSince(q.Day()) <= maxPriceAge, nil
}
