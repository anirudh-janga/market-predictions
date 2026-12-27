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
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// ModelVersion names the models behind a forecast. Raise it whenever a change would alter
// a forecast, so that the record can tell them apart.
const ModelVersion = "1"

const rangeLevel = 0.8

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
		"How much of a portfolio's premium one company keeps is a judgement, not an estimate; it was never tested.",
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

// Outlook is the forecast for one horizon. Returns are yearly, after inflation and with
// dividends.
type Outlook struct {
	Years       int     `json:"years"`
	Return      float64 `json:"middling_return"`
	Low         float64 `json:"range_low"`
	High        float64 `json:"range_high"`
	Level       float64 `json:"range_probability"`
	Gains       float64 `json:"chance_of_gain"`
	BeatsMarket float64 `json:"chance_of_beating_market"`
	Lean        float64 `json:"supported_lean"`
}

// Reason is one studied premium applied to the company.
type Reason struct {
	Model   string  `json:"model"`
	Finding string  `json:"finding"`
	Side    string  `json:"side"` // for, against or neutral
	Score   float64 `json:"score"`
	Decile  int     `json:"decile"`
	Effect  float64 `json:"claimed_effect_first_year"` // beyond the market, if the claim held
	Grades  []Grade `json:"evidence"`
}

// Grade is the evidence for a model at one horizon.
type Grade struct {
	Years int    `json:"years"`
	Grade string `json:"grade"`
	Text  string `json:"meaning"`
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
func (s *Service) Analyse(ctx context.Context, ticker string) (Analysis, error) {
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
func (s *Service) analyse(ctx context.Context, t domain.Ticker, b background, keep bool) (Analysis, error) {
	l, err := s.followed(ctx, t)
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
		views := b.views(ranks, h, s.evidence)
		o, err := company.Forecast(b.markets[h], risk, views)
		if err != nil {
			return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
		}
		f, err := record(t, b.day, snapshot.Quote(), o)
		if err != nil {
			return Analysis{}, err
		}
		forecasts = append(forecasts, f)
		shown := outlook(f)
		shown.Lean = o.SupportedLean()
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
func (s *Service) look(ctx context.Context, l domain.Listing, b background) (company.Snapshot, error) {
	all := slices.Clone(b.shared)
	for _, i := range sec.Items() {
		series, err := s.store.Series(ctx, sec.SeriesName(l.CIK(), i))
		if errors.Is(err, domain.ErrNotFound) {
			continue // the snapshot names what it lacks
		}
		if err != nil {
			return company.Snapshot{}, err
		}
		all = append(all, series)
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

func record(t domain.Ticker, day domain.Date, q domain.Quote, o company.Outlook) (domain.Forecast, error) {
	level, err := domain.NewProbability(rangeLevel)
	if err != nil {
		return domain.Forecast{}, err
	}
	i, err := o.Range(level)
	if err != nil {
		return domain.Forecast{}, err
	}
	return domain.NewForecast(t, day, q, o.Horizon(), ModelVersion, o.Return(), i, o.Gains(), o.BeatsMarket())
}

func outlook(f domain.Forecast) Outlook {
	return Outlook{
		Years: f.Horizon().Years(), Return: f.Return(),
		Low: f.Range().Low(), High: f.Range().High(), Level: f.Range().Level().Float(),
		Gains: f.Gains().Float(), BeatsMarket: f.BeatsMarket().Float(),
	}
}

// summarise puts the supported lean into words, and says why when there is none.
func (s *Service) summarise(supported float64, ranks []company.Rank) string {
	measured := slices.ContainsFunc(ranks, func(r company.Rank) bool { return s.supports(r.Sort(), domain.Horizons()...) })
	proven := slices.ContainsFunc(rankedSorts(), func(sort string) bool { return s.supports(sort, domain.Horizons()...) })
	switch {
	case !proven:
		return "neutral: no model here has shown that it can tell"
	case !measured:
		return "neutral: the models with evidence could not be measured for this company"
	case supported > 0.2:
		return "bullish"
	case supported < -0.2:
		return "bearish"
	default:
		return "neutral"
	}
}

// supports reports whether evidence supports a premium at any of the horizons.
func (s *Service) supports(sort string, horizons ...domain.Horizon) bool {
	return slices.ContainsFunc(horizons, func(h domain.Horizon) bool {
		f, _ := s.evidence.Find(evidence.PremiumName(sort), h)
		return f.Grade().Weight() > 0
	})
}

func (s *Service) reasons(ranks []company.Rank, b background) []Reason {
	var out []Reason
	for _, r := range ranks {
		side := "neutral"
		if r.Score() > 0.2 {
			side = "for"
		} else if r.Score() < -0.2 {
			side = "against"
		}
		reason := Reason{
			Model: evidence.PremiumName(r.Sort()), Finding: finding(r), Side: side, Score: r.Score(), Decile: r.Decile(),
			Effect: company.NewView(r, b.effects[premium{r.Sort(), domain.OneYear}], evidence.Untested, domain.OneYear).Effect(),
		}
		for _, h := range domain.Horizons() {
			f, _ := s.evidence.Find(reason.Model, h)
			reason.Grades = append(reason.Grades, Grade{h.Years(), f.Grade().Letter(), f.Grade().String()})
		}
		out = append(out, reason)
	}
	return out
}

// finding puts a rank into words.
func finding(r company.Rank) string {
	text := map[string]string{
		"value":         "book value is %.2f times the market value",
		"profitability": "operating profit is %.0f%% of book value",
		"investment":    "total assets changed by %.0f%% in a year",
		"momentum":      "the price changed by %.0f%% in the year to last month",
	}[r.Sort()]
	return fmt.Sprintf(text+"; tenth %d of 10 among US companies", r.Value(), r.Decile())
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
	day     domain.Date
	shared  []timeline.Series
	markets map[domain.Horizon]company.Market
	effects map[premium]float64 // yearly return beyond the market of a portfolio with score +1
}

type premium struct {
	sort    string
	horizon domain.Horizon
}

func rankedSorts() []string { return []string{"value", "profitability", "investment", "momentum"} }

func (s *Service) background(ctx context.Context) (background, error) {
	b := background{day: s.today(), markets: map[domain.Horizon]company.Market{}, effects: map[premium]float64{}}
	names := []string{french.FactorSeries("us", "mkt-rf"), french.FactorSeries("us", "rf")}
	for _, sort := range rankedSorts() {
		for percent := 10; percent <= 90; percent += 10 {
			names = append(names, french.BreakpointSeries(sort, percent))
		}
	}
	for _, name := range names {
		series, err := s.store.Series(ctx, name)
		if errors.Is(err, domain.ErrNotFound) {
			return background{}, fmt.Errorf("the research data is incomplete, refresh first: %w", err)
		}
		if err != nil {
			return background{}, err
		}
		b.shared = append(b.shared, series)
	}
	for _, h := range domain.Horizons() {
		if err := s.fit(ctx, h, &b); err != nil {
			return background{}, fmt.Errorf("fit models: %w", err)
		}
	}
	return b, nil
}

// fit learns the market's past returns and each premium from everything known today.
func (s *Service) fit(ctx context.Context, h domain.Horizon, b *background) error {
	market, err := study.Market(ctx, s.store, h)
	if err != nil {
		return err
	}
	history, err := market.History()
	if err != nil {
		return err
	}
	if b.markets[h], err = company.NewMarket(h, history.KnownBy(b.day.LastFullMonth()).Outcomes()); err != nil {
		return err
	}
	for _, sort := range rankedSorts() {
		if b.effects[premium{sort, h}], err = s.effect(ctx, sort, h, b.day); err != nil {
			return fmt.Errorf("%s: %w", sort, err)
		}
	}
	return nil
}

func (s *Service) effect(ctx context.Context, sort string, h domain.Horizon, day domain.Date) (float64, error) {
	deciles, err := study.CrossSection(ctx, s.store, sort, h)
	if err != nil {
		return 0, err
	}
	history, err := deciles.History()
	if err != nil {
		return 0, err
	}
	m, err := evidence.PremiumModel(sort)
	if err != nil {
		return 0, err
	}
	fitted, err := m.Fit(history.KnownBy(day.LastFullMonth()))
	if err != nil {
		return 0, err
	}
	top, err := model.NewCase("top", map[model.Feature]float64{study.Score: 1})
	if err != nil {
		return 0, err
	}
	return fitted.Predict(top)
}

func (b background) views(ranks []company.Rank, h domain.Horizon, found evidence.Report) []company.View {
	out := make([]company.View, len(ranks))
	for i, r := range ranks {
		f, _ := found.Find(evidence.PremiumName(r.Sort()), h) // a missing finding grades as untested
		out[i] = company.NewView(r, b.effects[premium{r.Sort(), h}], f.Grade(), h)
	}
	return out
}
