package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/forecast"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

type forecastStore interface {
	companyFinder
	Companies(ctx context.Context) ([]domain.Listing, error)
	Series(ctx context.Context, name timeline.Name) (timeline.Series, error)
	Quotes(ctx context.Context, t domain.Ticker, until domain.Date) ([]domain.Quote, error)
	SaveForecasts(ctx context.Context, forecasts []domain.Forecast) (int, error)
	Forecasts(ctx context.Context) ([]domain.Forecast, error)
}

// forecasts holds the use cases that make forecasts, compare them, and judge them later.
type forecasts struct {
	store    forecastStore
	evidence evidence.Report
	clock    clock
}

// Analysis is everything the program can say about a company on a day.
type Analysis struct {
	Notice      string    `json:"notice"`
	Company     Company   `json:"company"`
	Day         string    `json:"day"`
	Price       float64   `json:"price_usd"`
	PriceDay    string    `json:"price_day"`
	MarketValue float64   `json:"market_value_usd"`
	Lean        Lean      `json:"lean"`
	Outlooks    []Outlook `json:"outlooks"`
	Reasons     []Reason  `json:"reasons"`
	FairValue   FairValue `json:"fair_value"`
	Risk        Risk      `json:"risk"`
	Unknown     []string  `json:"cannot_say"`
	Caveats     []string  `json:"caveats"`
	Record      string    `json:"record"` // which forecast of the day will be reviewed
}

// caveats must accompany every forecast for a company.
func caveats() []string {
	return []string{
		"The studies were of large portfolios that keep replacing their members, not of single companies.",
		"That one company keeps the whole of a portfolio's premium for a quarter is a judgement; it was never tested.",
		"The fair-value models are untested.",
	}
}

// What Analysis.Record can say.
const (
	recordNone    = "only a look; analyse the company to keep a forecast for review"
	recordKept    = "this forecast was kept for review"
	recordEarlier = "an earlier forecast from today is the one kept for review"
)

// Lean is the meter from -1, bearish, to +1, bullish, averaged over the horizons.
type Lean struct {
	Supported float64 `json:"supported"` // by models with evidence; 0 when there are none
	Suggested float64 `json:"suggested"` // by all models alike, proven or not
	Summary   string  `json:"summary"`
}

// Outlook is the forecast for one horizon. Returns are over the whole horizon, with
// dividends and before inflation.
type Outlook struct {
	Horizon     string  `json:"horizon"`
	Return      float64 `json:"middling_return"`
	Low         float64 `json:"range_low"`
	High        float64 `json:"range_high"`
	Level       float64 `json:"range_probability"`
	Gains       float64 `json:"chance_of_gain"`
	BeatsMarket float64 `json:"chance_of_beating_market"`
	Lean        float64 `json:"supported_lean"`
	Width       string  `json:"range_width_from,omitempty"`
}

// Reason is one studied premium applied to the company.
type Reason struct {
	Model   string  `json:"model"`
	Finding string  `json:"finding"`
	Side    string  `json:"side"` // for, against or neutral
	Score   float64 `json:"score"`
	Decile  int     `json:"decile"`
	Effect  float64 `json:"claimed_yearly_effect"` // beyond the market, if the claim held
	Grades  []Grade `json:"evidence"`
}

// Grade is the evidence for a model at one horizon.
type Grade struct {
	Horizon string `json:"horizon"`
	Grade   string `json:"grade"`
	Text    string `json:"meaning"`
}

// FairValue holds estimates of what a share is worth. The models are untested.
type FairValue struct {
	Evidence     string     `json:"evidence"`
	Estimates    []Estimate `json:"estimates"`
	Agreement    *float64   `json:"agreement,omitempty"` // 1 when estimates are equal, 0 when they differ twofold
	HalfwayYears *float64   `json:"years_to_close_half_the_gap,omitempty"`
}

// Estimate is one model's fair value.
type Estimate struct {
	Model string  `json:"model"`
	Price float64 `json:"price_usd"`
	Gap   float64 `json:"gap_to_price"` // 0.1 means worth 10% more than the price
}

// Risk describes past movements.
type Risk struct {
	Beta float64 `json:"beta"`
	Own  float64 `json:"own_yearly_volatility"`
}

// Analyse forecasts a followed company from what is stored, and keeps the forecast for
// later review.
func (s forecasts) Analyse(ctx context.Context, ticker string) (Analysis, error) {
	t, err := domain.NewTicker(ticker)
	if err != nil {
		return Analysis{}, err
	}
	b, err := s.background(ctx)
	if err != nil {
		return Analysis{}, err
	}
	return s.analyse(ctx, t, b, true)
}

// analyse keeps the forecast only if asked, because the first one of a day is final.
func (s forecasts) analyse(ctx context.Context, t domain.Ticker, b background, keep bool) (Analysis, error) {
	l, err := followed(ctx, s.store, t)
	if err != nil {
		return Analysis{}, err
	}
	snapshot, err := s.look(ctx, l, b)
	if err != nil {
		return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
	}
	risk, err := snapshot.Risk()
	if err != nil {
		return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
	}
	ranks, missing := snapshot.Ranks()
	out := Analysis{
		Notice: Notice, Company: describe(l), Day: b.day.String(),
		Price: snapshot.Price().USD(), PriceDay: snapshot.Quote().Day().String(), MarketValue: snapshot.MarketValue(),
		Risk: Risk{risk.Beta(), risk.Own()}, Caveats: caveats(), Record: recordEarlier,
	}
	out.explainMissing(missing)
	var forecasts []domain.Forecast
	for _, h := range domain.Horizons() {
		o, err := b.forecaster.Outlook(ranks, risk, h)
		if err != nil {
			return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
		}
		plain, err := b.forecaster.Plain(ranks, risk, h)
		if err != nil {
			return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
		}
		f, err := forecast.Record(t, b.day, snapshot.Quote(), o, plain)
		if err != nil {
			return Analysis{}, err
		}
		forecasts = append(forecasts, f)
		shown := outlook(f)
		shown.Lean, shown.Width = o.SupportedLean(), widthFrom(o.Method())
		out.Outlooks = append(out.Outlooks, shown)
		out.Lean.Supported += o.SupportedLean() / float64(len(domain.Horizons()))
		out.Lean.Suggested = o.SuggestedLean() // the same at every horizon
	}
	out.Lean.Summary = s.summarise(out.Lean.Supported, ranks)
	out.Reasons = s.reasons(ranks, b)
	out.addFairValue(snapshot, risk)
	if !keep {
		out.Record = recordNone
		return out, nil
	}
	added, err := s.store.SaveForecasts(ctx, forecasts)
	if err != nil {
		return Analysis{}, err
	}
	if added > 0 {
		out.Record = recordKept
	}
	return out, nil
}

// look gathers the company's own series beside those shared by all.
func (s forecasts) look(ctx context.Context, l domain.Listing, b background) (company.Snapshot, error) {
	all := slices.Clone(b.shared)
	for _, i := range series.Items() {
		kept, err := s.store.Series(ctx, series.Account(l.CIK(), i))
		if errors.Is(err, domain.ErrNotFound) {
			continue // the snapshot names what it lacks
		}
		if err != nil {
			return company.Snapshot{}, err
		}
		all = append(all, kept)
	}
	library, err := timeline.NewLibrary(all...)
	if err != nil {
		return company.Snapshot{}, err
	}
	prices, err := s.store.Quotes(ctx, l.Ticker(), b.day)
	if errors.Is(err, domain.ErrNotFound) {
		return company.Snapshot{}, fmt.Errorf("%w; refresh the data, or import a price file", err)
	}
	if err != nil {
		return company.Snapshot{}, err
	}
	return company.Look(library, l.CIK(), prices, b.day)
}

// widthFrom puts the method behind the width of a range into words.
func widthFrom(method string) string {
	if method == company.PastAverage {
		return "how much the price moved on average, as there are too few daily prices to say more"
	}
	return "how much the price moved lately (" + method + ")"
}

func outlook(f domain.Forecast) Outlook {
	h := f.Horizon()
	return Outlook{
		Horizon: h.String(), Return: h.Total(f.Return()),
		Low: h.Total(f.Range().Low()), High: h.Total(f.Range().High()), Level: f.Range().Level().Float(),
		Gains: f.Gains().Float(), BeatsMarket: f.BeatsMarket().Float(),
	}
}

// summarise puts the supported lean into words, and says why when there is none.
func (s forecasts) summarise(supported float64, ranks []company.Rank) string {
	measured := slices.ContainsFunc(ranks, func(r company.Rank) bool { return s.evidence.Supports(r.Premium(), domain.Horizons()...) })
	proven := slices.ContainsFunc(premium.ForCompanies(), func(p premium.Premium) bool { return s.evidence.Supports(p, domain.Horizons()...) })
	switch {
	case !proven:
		return "neutral: no model here has shown that it can tell"
	case !measured:
		return "neutral: the models with evidence could not be measured for this company"
	}
	return map[forecast.Direction]string{
		forecast.Up: "bullish", forecast.Down: "bearish", forecast.Neither: "neutral",
	}[forecast.DirectionOf(supported)]
}

func (s forecasts) reasons(ranks []company.Rank, b background) []Reason {
	sides := map[forecast.Direction]string{forecast.Up: "for", forecast.Down: "against", forecast.Neither: "neutral"}
	var out []Reason
	for _, r := range ranks {
		reason := Reason{
			Model: r.Premium().Model(), Finding: r.String(), Side: sides[forecast.DirectionOf(r.Score())],
			Score: r.Score(), Decile: r.Decile(), Effect: b.forecaster.Claimed(r),
		}
		for _, h := range domain.Horizons() {
			g := s.evidence.GradeOf(r.Premium(), h)
			reason.Grades = append(reason.Grades, Grade{h.String(), g.Letter(), g.String()})
		}
		out = append(out, reason)
	}
	return out
}

func (a *Analysis) explainMissing(missing map[string]error) {
	for _, name := range slices.Sorted(maps.Keys(missing)) {
		a.Unknown = append(a.Unknown, fmt.Sprintf("%s: %s", name, missing[name]))
	}
}

func (a *Analysis) addFairValue(s company.Snapshot, r company.Risk) {
	estimates, missing := s.FairValues(r)
	a.explainMissing(missing)
	a.FairValue.Evidence = evidence.Untested.String()
	for _, e := range estimates {
		a.FairValue.Estimates = append(a.FairValue.Estimates, Estimate{e.Model(), e.Price().USD(), e.Price().USD()/s.Price().USD() - 1})
	}
	if x, ok := company.Agreement(estimates); ok {
		a.FairValue.Agreement = &x
	}
	months, ok := s.TimeToFairValue()
	if !ok {
		a.Unknown = append(a.Unknown, "time to fair value: the price-to-earnings ratio shows no reliable return to an average")
		return
	}
	years := months / 12
	a.FairValue.HalfwayYears = &years
}

// background is what all companies share on a day.
type background struct {
	day        domain.Date
	shared     []timeline.Series
	forecaster forecast.Forecaster
}

func (s forecasts) background(ctx context.Context) (background, error) {
	b := background{day: s.clock.today()}
	for _, name := range company.SharedSeries() {
		kept, err := s.store.Series(ctx, name)
		if errors.Is(err, domain.ErrNotFound) {
			return background{}, fmt.Errorf("the research data is incomplete, refresh first: %w", err)
		}
		if err != nil {
			return background{}, err
		}
		b.shared = append(b.shared, kept)
	}
	var err error
	b.forecaster, err = forecast.Learn(ctx, s.store, s.evidence, b.day)
	return b, err
}
