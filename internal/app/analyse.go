package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/chance"
	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/forecast"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

type forecastStore interface {
	companyFinder
	Companies(ctx context.Context) ([]domain.Listing, error)
	Series(ctx context.Context, name timeline.Name) (timeline.Series, error)
	Quotes(ctx context.Context, t domain.Ticker, until domain.Date) ([]domain.Quote, error)
	SaveForecasts(ctx context.Context, forecasts []domain.Forecast) (int, error)
	Forecasts(ctx context.Context) ([]domain.Forecast, error)
	AllOpinions(ctx context.Context) ([]domain.Opinion, error)
}

// forecasts holds the use cases that make forecasts, compare them, and judge them later.
type forecasts struct {
	store    forecastStore
	evidence evidence.Report
	expert   Expert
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
	Direction   string    `json:"direction"` // what can be said about which way the price goes
	Outlooks    []Outlook `json:"outlooks"`
	FairValue   FairValue `json:"fair_value"`
	Risk        Risk      `json:"risk"`
	Unknown     []string  `json:"cannot_say"`
	Caveats     []string  `json:"caveats"`
	Record      string    `json:"record"` // which forecast of the day will be reviewed
}

// caveats must accompany every forecast for a company.
func caveats() []string {
	return []string{
		"The chances rest on how much a price moves, which was studied on whole industries, not on single companies.",
		"The chances assume a bell curve, which makes crashes look rarer than they are.",
		"The fair-value models are untested.",
	}
}

// noDirection goes with every forecast. Change it if a study ever supports such a model.
const noDirection = "No model here has shown that it can tell which way a price goes."

// What Analysis.Record can say.
const (
	recordNone    = "only a look; analyse the company to keep a forecast for review"
	recordKept    = "this forecast was kept for review"
	recordEarlier = "an earlier forecast from today is the one kept for review"
)

// Outlook is the forecast for one horizon. Returns are over the whole horizon, with
// dividends and before inflation.
type Outlook struct {
	Horizon     string  `json:"horizon"`
	Return      float64 `json:"middling_return"`
	Low         float64 `json:"range_low"`
	High        float64 `json:"range_high"`
	Level       float64 `json:"range_probability"`
	Gains       float64 `json:"chance_of_gain"`
	BigGain     float64 `json:"chance_of_gain_over_10_percent"`
	BigLoss     float64 `json:"chance_of_loss_over_10_percent"`
	BeatsMarket float64 `json:"chance_of_beating_market"`
	Width       string  `json:"range_width_from,omitempty"`
	Methods     []Share `json:"methods,omitempty"`
}

// Share is a method behind the width of a range: how much it counts, and the yearly volatility
// that it expects. One that counts for nothing is kept to be compared later.
type Share struct {
	Method     string  `json:"method"`
	Weight     float64 `json:"weight"`
	Volatility float64 `json:"expected_yearly_volatility"`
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
	out := Analysis{
		Notice: Notice, Company: describe(l), Day: b.day.String(),
		Price: snapshot.Price().USD(), PriceDay: snapshot.Quote().Day().String(), MarketValue: snapshot.MarketValue(),
		Risk: Risk{risk.Beta(), risk.Own()}, Direction: noDirection, Caveats: caveats(), Record: recordEarlier,
	}
	var forecasts []domain.Forecast
	for _, h := range domain.Horizons() {
		sum, err := s.expert.ask(ctx, risk, h)
		if ctx.Err() != nil {
			return Analysis{}, ctx.Err()
		}
		if err != nil {
			out.Unknown = append(out.Unknown, fmt.Sprintf("what Chronos-3 expects for %s: %s", h, err))
		}
		estimates, err := b.forecaster.Estimates(risk, h, sum)
		if err != nil {
			return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
		}
		o, shares, err := b.forecaster.Outlook(risk, h, estimates)
		if err != nil {
			return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
		}
		plain, err := b.forecaster.Plain(risk, h)
		if err != nil {
			return Analysis{}, fmt.Errorf("analyse %s: %w", t, err)
		}
		f, err := forecast.Record(t, b.day, snapshot.Quote(), o, plain, estimates)
		if err != nil {
			return Analysis{}, err
		}
		forecasts = append(forecasts, f)
		shown := outlook(f)
		shown.Width, shown.Methods = widthFrom(shares), methods(estimates, shares)
		out.Outlooks = append(out.Outlooks, shown)
	}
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

// widthFrom puts what is behind the width of a range into words.
func widthFrom(shares []volatility.Share) string {
	if len(shares) == 0 {
		return "how much the price moved on average, as there are too few daily prices to say more"
	}
	parts := make([]string, len(shares))
	for i, s := range shares {
		parts[i] = fmt.Sprintf("%s %.0f%%", s.Method, 100*s.Weight)
	}
	return "how much the price moved lately (" + strings.Join(parts, ", ") + ")"
}

func methods(estimates []domain.Estimate, shares []volatility.Share) []Share {
	var out []Share
	for _, e := range estimates {
		one := Share{Method: e.Method(), Volatility: e.Volatility()}
		if i := slices.IndexFunc(shares, func(s volatility.Share) bool { return s.Method == e.Method() }); i >= 0 {
			one.Weight = shares[i].Weight
		}
		out = append(out, one)
	}
	return out
}

func outlook(f domain.Forecast) Outlook {
	h := f.Horizon()
	return Outlook{
		Horizon: h.String(), Return: h.Total(f.Return()),
		Low: h.Total(f.Range().Low()), High: h.Total(f.Range().High()), Level: f.Range().Level().Float(),
		Gains: f.Gains().Float(), BigGain: chance.BigGain.In(f), BigLoss: chance.BigLoss.In(f),
		BeatsMarket: f.BeatsMarket().Float(),
	}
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
	record, err := s.record(ctx)
	if err != nil {
		return background{}, err
	}
	b.forecaster, err = forecast.Learn(ctx, s.store, s.evidence, s.expert.Tested, record, b.day)
	return b, err
}
