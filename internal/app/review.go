package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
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

func (s *Service) analyseNamed(ctx context.Context, name string, b background) (Analysis, error) {
	t, err := domain.NewTicker(name)
	if err != nil {
		return Analysis{}, err
	}
	return s.analyse(ctx, t, b)
}

func (s *Service) basis() string {
	const chance = "chance of a gain over five years"
	supported := func(sort string) bool { return s.supports(sort, domain.FiveYears) }
	if !slices.ContainsFunc(rankedSorts(), supported) {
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

// settleDays is how many days before the due day the price that settles a forecast may
// be, and how long after it to wait for prices to arrive before giving up.
const settleDays = 31

// Review returns every forecast kept, judged if its time has come.
func (s *Service) Review(ctx context.Context) (Review, error) {
	forecasts, err := s.store.Forecasts(ctx)
	if err != nil {
		return Review{}, err
	}
	out := Review{
		Notice: Notice,
		Note:   "Judged on the share price alone. Forecasts include dividends and take off inflation, which often roughly cancel but need not. Forecasts due without a price are often of companies that failed: leaving them out would flatter the record.",
	}
	for _, f := range forecasts {
		r, err := s.judge(ctx, f)
		if err != nil {
			return Review{}, err
		}
		out.add(r)
	}
	return out, nil
}

func (r *Review) add(item Result) {
	r.Items = append(r.Items, item)
	switch item.Status {
	case statusJudged:
		r.Judged++
		if *item.Inside {
			r.Inside++
		}
	case statusNoPrice:
		r.NoPrice++
	default:
		r.Waiting++
	}
}

// judge settles a forecast with the last price up to its due day, once a later price shows
// that none is missing, so that a verdict does not change afterwards. The price at the
// start is read again from the store, because a split since then restates it.
func (s *Service) judge(ctx context.Context, f domain.Forecast) (Result, error) {
	out := Result{
		Ticker: f.Ticker().String(), Made: f.Made().String(), Due: f.Due().String(), Outlook: outlook(f), Status: statusWaiting,
	}
	prices, err := s.store.Quotes(ctx, f.Ticker(), s.today())
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return out, err
	}
	complete := len(prices) > 0 && !prices[len(prices)-1].Day().Before(f.Due())
	if !complete && s.today().DaysSince(f.Due()) <= settleDays {
		return out, nil
	}
	first, okFirst := priceOn(prices, f.Quote().Day())
	last, okLast := priceOn(prices, f.Due())
	if !okFirst || !okLast {
		out.Status = statusNoPrice
		return out, nil
	}
	growth := math.Pow(last/first, 1/float64(f.Horizon().Years())) - 1
	inside := f.Range().Contains(growth)
	out.Status, out.Growth, out.Inside = statusJudged, &growth, &inside
	return out, nil
}

// priceOn returns the last price up to a day, if there is one from the month before it.
func priceOn(prices []domain.Quote, day domain.Date) (float64, bool) {
	n := sort.Search(len(prices), func(i int) bool { return prices[i].Day().After(day) })
	if n == 0 || day.DaysSince(prices[n-1].Day()) > settleDays {
		return 0, false
	}
	return prices[n-1].Price().USD(), true
}
