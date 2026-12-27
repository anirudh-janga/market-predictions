package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Calculator does the numerical work.
type Calculator interface {
	MeanAboveZero(context.Context, compute.MeanInput) (compute.MeanTest, error)
	PermutationEntropy(context.Context, compute.EntropyInput) (compute.Entropy, error)
	LongMemory(context.Context, compute.MemoryInput) (compute.Memory, error)
	Nonlinearity(context.Context, compute.NonlinearityInput) (compute.Nonlinearity, error)
	Volatility(context.Context, compute.VolatilityInput) (compute.Volatility, error)
	Simulation(context.Context, compute.SimulationInput) (compute.Simulation, error)
	State() compute.State
}

// USMarket is the subject of calculations about the whole US market.
const USMarket = "us-market"

// Calculation is a finished calculation about a company or the market.
type Calculation struct {
	Notice   string         `json:"notice"`
	Kind     string         `json:"kind"`
	Title    string         `json:"title"`
	Subject  string         `json:"subject"`
	Made     string         `json:"made"`
	From     string         `json:"from"` // first month of the returns used
	To       string         `json:"to"`
	Months   int            `json:"months"`
	Data     string         `json:"data"`     // what the returns include
	Evidence string         `json:"evidence"` // how far to trust it as a forecast
	Lines    []Line         `json:"lines"`
	Figures  map[string]any `json:"figures"` // every number, unrounded
}

// Line is one result in words.
type Line struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// Kind is a calculation that can be run.
type Kind struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	About string `json:"about"`
}

// kind joins a description to the code that runs it, which returns words and all figures.
type kind struct {
	Kind
	run func(context.Context, Calculator, sample) ([]Line, map[string]any, error)
}

func kinds() []kind {
	return []kind{
		{Kind{"returns", "Average return", "Average yearly return so far, and whether it could be luck."}, averageReturn},
		{Kind{"volatility", "Expected volatility", "Volatility over 1, 3 and 5 years from a model in which it changes."}, expectedVolatility},
		{Kind{"chaos", "Chaos and memory", "Whether returns show order, memory or structure beyond linear correlation."}, chaosMeasures},
		{Kind{"simulation", "Simulated paths", "Ten thousand price paths over 5 years, drawn from past shocks."}, simulatedPaths},
	}
}

// Kinds lists the calculations.
func (s *Service) Kinds() []Kind {
	var out []Kind
	for _, k := range kinds() {
		out = append(out, k.Kind)
	}
	return out
}

// sample is the data for a calculation: log returns, one per month.
type sample struct {
	Returns []float64
	Growth  float64 // average of the US market, for simulations
	Data    string
	last    domain.Month
}

// recipe is raised when a calculation changes without any change in its data or scripts.
const recipe = 1

// Calculate runs a calculation on stored data and keeps the result. If nothing that goes
// in has changed since, it returns the kept result at once.
func (s *Service) Calculate(ctx context.Context, name, subject string) (Calculation, error) {
	i := slices.IndexFunc(kinds(), func(k kind) bool { return k.Name == name })
	if i < 0 {
		return Calculation{}, fmt.Errorf("there is no calculation %q; choose from %s", name, strings.Join(kindNames(), ", "))
	}
	k := kinds()[i]
	subject, data, err := s.sample(ctx, subject)
	if err != nil {
		return Calculation{}, fmt.Errorf("calculate %s: %w", name, err)
	}
	inputs, err := json.Marshal([]any{recipe, s.worker.Version, name, subject, data.last.String(), data})
	if err != nil {
		return Calculation{}, err
	}
	key := fmt.Sprintf("%x", sha256.Sum256(inputs))
	kept, err := s.store.Calculation(ctx, key)
	if errors.Is(err, domain.ErrNotFound) {
		kept, err = s.calculate(ctx, k, subject, key, data)
	}
	if err == nil {
		err = s.store.SaveCalculation(ctx, kept) // also makes an older result current again
	}
	if err != nil {
		return Calculation{}, fmt.Errorf("calculate %s for %s: %w", name, subject, err)
	}
	return s.show(kept)
}

// CalculateAll runs every kind, or only those named. Those that fail are named with the
// reason, and do not stop the others.
func (s *Service) CalculateAll(ctx context.Context, subject string, names ...string) (done []Calculation, failed []string) {
	if len(names) == 0 {
		names = kindNames()
	}
	for _, name := range names {
		c, err := s.Calculate(ctx, name, subject)
		if err != nil {
			failed = append(failed, err.Error())
			continue
		}
		done = append(done, c)
	}
	return done, failed
}

func (s *Service) calculate(ctx context.Context, k kind, subject, key string, data sample) (domain.Calculation, error) {
	lines, figures, err := k.run(ctx, s.worker, data)
	if err != nil {
		return domain.Calculation{}, err
	}
	n := len(data.Returns)
	text, err := json.Marshal(Calculation{
		Kind: k.Name, Title: k.Title, Subject: subject, Made: s.today().String(),
		From: data.last.Add(1 - n).String(), To: data.last.String(), Months: n, Data: data.Data,
		Lines: lines, Figures: figures,
	})
	if err != nil {
		return domain.Calculation{}, err
	}
	return domain.NewCalculation(k.Name, subject, key, s.today(), text)
}

// Calculations returns the current result of each kind about a company or the market.
func (s *Service) Calculations(ctx context.Context, subject string) ([]Calculation, error) {
	subject, _, err := s.subject(ctx, subject)
	if err != nil {
		return nil, err
	}
	kept, err := s.store.Calculations(ctx, subject)
	if err != nil {
		return nil, err
	}
	var out []Calculation
	for _, k := range kept {
		c, err := s.show(k)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// show adds what must be current and is therefore not kept.
func (s *Service) show(kept domain.Calculation) (Calculation, error) {
	var out Calculation
	if err := json.Unmarshal(kept.Result(), &out); err != nil {
		return Calculation{}, fmt.Errorf("read the kept %s for %s: %w", kept.Kind(), kept.Subject(), err)
	}
	out.Notice, out.Evidence = Notice, s.standing(kept.Kind())
	return out, nil
}

// standing says how far a calculation can be trusted as a forecast.
func (s *Service) standing(kind string) string {
	switch kind {
	case "returns":
		return "describes the past; it is not a forecast"
	case "volatility":
		return "as a forecast of US market risk: " + s.grades("garch")
	case "chaos":
		return fmt.Sprintf("as a forecast of US market risk: entropy %s; memory %s", s.grades("entropy"), s.grades("hurst"))
	default:
		return "untested; a picture of its assumptions, not a forecast"
	}
}

// grades gives a model's grade at every horizon in words.
func (s *Service) grades(model string) string {
	var out []string
	for _, h := range domain.Horizons() {
		f, _ := s.evidence.Find(model, h)
		out = append(out, f.Grade().String())
	}
	if len(slices.Compact(slices.Clone(out))) == 1 {
		return out[0]
	}
	return strings.Join(out, "/") + " over 1/3/5 years"
}

func kindNames() []string {
	var names []string
	for _, k := range kinds() {
		names = append(names, k.Name)
	}
	return names
}

// parseSubject returns the subject in its usual form, and the ticker if it is a company.
func parseSubject(subject string) (string, *domain.Ticker, error) {
	if strings.EqualFold(subject, USMarket) {
		return USMarket, nil, nil
	}
	t, err := domain.NewTicker(subject)
	if err != nil {
		return "", nil, err
	}
	return t.String(), &t, nil
}

// subject returns the subject in its usual form, and the ticker if it is a company. The
// company must be followed.
func (s *Service) subject(ctx context.Context, name string) (string, *domain.Ticker, error) {
	name, ticker, err := parseSubject(name)
	if err == nil && ticker != nil {
		_, err = s.followed(ctx, *ticker)
	}
	return name, ticker, err
}

func (s *Service) sample(ctx context.Context, subject string) (string, sample, error) {
	subject, ticker, err := s.subject(ctx, subject)
	if err != nil {
		return "", sample{}, err
	}
	market, last, err := s.marketReturns(ctx)
	if err != nil {
		return "", sample{}, err
	}
	growth := mean(market)
	if ticker == nil {
		return subject, sample{market, growth, "US market returns with dividends", last}, nil
	}
	prices, err := s.store.Quotes(ctx, *ticker, s.today())
	if err != nil {
		return "", sample{}, err
	}
	own, last := latestRun(company.MonthEnds(prices, lastEnd(prices)))
	if len(own) == 0 {
		return "", sample{}, fmt.Errorf("%s has no two months of prices in a row; refresh, or import prices", ticker)
	}
	return subject, sample{own, growth, "price changes without dividends", last}, nil
}

// marketReturns returns the log returns of the US market in every month known today.
func (s *Service) marketReturns(ctx context.Context) ([]float64, domain.Month, error) {
	names := study.MarketSeries()
	all := make([]timeline.Series, len(names))
	var first, last domain.Month
	for i, name := range names {
		series, err := s.store.Series(ctx, name)
		if err != nil {
			return nil, last, fmt.Errorf("%w; refresh first", err)
		}
		all[i] = series
		from, to := series.Span()
		if i == 0 || from.Sub(first) > 0 {
			first = from
		}
		if i == 0 || to.Sub(last) < 0 {
			last = to
		}
	}
	library, err := timeline.NewLibrary(all...)
	if err != nil {
		return nil, last, err
	}
	out, ok := study.MarketReturns(library.AsOf(s.today()), last, last.Sub(first)+1)
	if !ok {
		return nil, last, errors.New("the market's returns have a gap; refresh first")
	}
	for i := range out {
		out[i] = math.Log1p(out[i])
	}
	return out, last, nil
}

// lastEnd returns the end of the last month that the prices cover. A month whose last price
// is long before its end is only partly covered, as after a refresh in the middle of it.
func lastEnd(prices []domain.Quote) domain.Date {
	if len(prices) == 0 {
		return domain.Date{}
	}
	const longestBreak = 5 // days without trading, with a holiday beside a weekend
	return prices[len(prices)-1].Day().AddDays(longestBreak)
}

// latestRun returns the log returns up to the newest month, back to the first gap.
func latestRun(prices map[domain.Month]float64) ([]float64, domain.Month) {
	var last domain.Month
	for m := range prices {
		if m.Sub(last) > 0 {
			last = m
		}
	}
	var out []float64
	for m := last; prices[m] > 0 && prices[m.Add(-1)] > 0; m = m.Add(-1) {
		out = append(out, math.Log(prices[m]/prices[m.Add(-1)]))
	}
	slices.Reverse(out)
	return out, last
}

func mean(x []float64) float64 {
	sum := 0.0
	for _, v := range x {
		sum += v
	}
	return sum / float64(len(x))
}
