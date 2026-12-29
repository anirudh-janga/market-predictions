package evidence

import (
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Fixed in docs/PREREGISTRATION.md for options prices.
const (
	optionsBase     = "three-windows" // the method that options are mixed with
	optionsMonths   = 36              // needed to learn a gap, and to learn a weight
	unlearnedWeight = 0.2
	companyShare    = 0.5 // of the market's gap and weight, for a single company
)

// OptionsReport is what the test of options prices found, at a quarter.
type OptionsReport struct {
	DataThrough string        `json:"data_through"` // last month with a known outcome
	Gap         float64       `json:"gap"`          // of the market's implied volatility over what followed, in logs
	Learned     float64       `json:"learned_weight"`
	Development OptionsTest   `json:"development"`
	Later       []OptionsTest `json:"later,omitempty"` // the market, then the company; empty if development failed
}

// OptionsTest compares forecasts with those of the base method. R² is against it.
type OptionsTest struct {
	Asset       string  `json:"asset"`
	From        string  `json:"from"` // first and last month in which a forecast was made
	To          string  `json:"to"`
	Months      int     `json:"months"`
	RSquared    float64 `json:"r2_of_mix"`
	PValue      float64 `json:"p_value"`
	Alone       float64 `json:"r2_of_options_alone"`
	Uncorrected float64 `json:"r2_of_options_uncorrected"`
}

// StartingWeight returns the share that options get beside the base method, by the registered
// rule.
func (r OptionsReport) StartingWeight() float64 {
	if !r.Development.promising() || len(r.Later) != 2 || r.Later[0].RSquared <= 0 {
		return 0
	}
	share := companyShare
	if r.Later[1].RSquared <= 0 {
		share /= 2
	}
	return math.Round(r.Learned*share*20) / 20
}

func (t OptionsTest) promising() bool { return t.RSquared > 0 && t.PValue < developmentP }

// priced is a month with an implied volatility. All figures are on the scale of the outcome.
type priced struct {
	month                  domain.Month
	base, implied, outcome float64
}

func (p priced) knownBy(t domain.Month) bool { return p.month.Add(quarterMonths).Sub(t) <= 0 }

const quarterMonths = 3

// Options tests whether options prices improve the forecasts of volatility. It looks at what
// came after 2006 only if development passes.
func Options(ctx context.Context, src study.Source) (OptionsReport, error) {
	market, err := pricedMonths(ctx, src, series.DailyMarket)
	if err != nil {
		return OptionsReport{}, err
	}
	var early, late []mixed
	for _, m := range market {
		gap, ok := gapBy(market, m.month)
		if !ok {
			continue
		}
		one := mixed{priced: m, options: m.implied - gap}
		if m.knownBy(developmentEnd()) {
			one.weight = weightBy(early, m.month)
			early = append(early, one)
		} else if m.month.Sub(developmentEnd()) > 0 {
			late = append(late, one)
		}
	}
	out := OptionsReport{Learned: weightBy(early, developmentEnd())}
	if out.Development, err = compare(series.DailyMarket, early); err != nil || !out.Development.promising() {
		return out, err
	}
	for i := range late {
		late[i].weight = out.Learned
	}
	last := market[len(market)-1].month.Add(quarterMonths)
	out.DataThrough = last.String()
	out.Gap, _ = gapBy(market, last)
	company, err := companyMonths(ctx, src, market, out.Learned)
	if err != nil {
		return OptionsReport{}, err
	}
	index, err := compare(series.DailyMarket, late)
	if err != nil {
		return OptionsReport{}, err
	}
	single, err := compare(series.Apple, company)
	out.Later = []OptionsTest{index, single}
	return out, err
}

func companyMonths(ctx context.Context, src study.Source, market []priced, learned float64) ([]mixed, error) {
	months, err := pricedMonths(ctx, src, series.Apple)
	if err != nil {
		return nil, err
	}
	var out []mixed
	for _, m := range months {
		if gap, ok := gapBy(market, m.month); ok {
			out = append(out, mixed{m, m.implied - gap*companyShare, learned * companyShare})
		}
	}
	return out, nil
}

// pricedMonths returns the months of an asset with an implied volatility and a known outcome,
// in order, with the forecast that the base method made then.
func pricedMonths(ctx context.Context, src study.Source, asset string) ([]priced, error) {
	fail := func(err error) ([]priced, error) { return nil, fmt.Errorf("options on %s: %w", asset, err) }
	s, err := study.Movement(ctx, src, domain.OneQuarter)
	if err != nil {
		return fail(err)
	}
	history, err := s.History()
	if err != nil {
		return fail(err)
	}
	implied := series.ImpliedVolatility(asset)
	lib, last, err := library(ctx, src, []timeline.Name{series.DailyVariance(asset), implied})
	if err != nil {
		return fail(err)
	}
	var out []priced
	for t := domain.MonthOf(1990, time.January); t.Add(quarterMonths).Sub(last) <= 0; t = t.Add(1) {
		end := t.Add(quarterMonths)
		yearly, known := lib.AsOf(t.End()).At(implied, t)
		past, complete := study.PastMovement(lib.AsOf(t.End()), asset, t)
		later, settled := lib.AsOf(end.End()).Window(series.DailyVariance(asset), end, quarterMonths)
		if !known || !complete || !settled {
			continue
		}
		base, err := baseForecast(history.KnownBy(t), asset, past)
		if err != nil {
			return fail(err)
		}
		out = append(out, priced{t, base, past.ChangeTo(yearly), past.Change(later)})
	}
	return out, nil
}

func baseForecast(known model.Training, asset string, past volatility.Past) (float64, error) {
	all := volatility.Models()
	i := slices.IndexFunc(all, func(m model.Regression) bool { return m.Name() == optionsBase })
	fitted, err := all[i].FitLinear(known)
	if err != nil {
		return 0, err
	}
	c, err := model.NewCase(asset, past.Features())
	if err != nil {
		return 0, err
	}
	return fitted.Predict(c)
}

// gapBy returns how far implied volatility sat above the outcomes that were known by a month.
func gapBy(market []priced, t domain.Month) (float64, bool) {
	var gaps []float64
	for _, m := range market {
		if m.knownBy(t) {
			gaps = append(gaps, m.implied-m.outcome)
		}
	}
	return stats.Mean(gaps), len(gaps) >= optionsMonths
}

// mixed is a month with the forecast from options and the weight it gets.
type mixed struct {
	priced
	options, weight float64
}

func (m mixed) mix() float64 { return m.at(m.weight) }

func (m mixed) at(weight float64) float64 { return (1-weight)*m.base + weight*m.options }

// weightBy returns the weight that did best in the months whose outcome was known.
func weightBy(months []mixed, t domain.Month) float64 {
	var known []mixed
	for _, m := range months {
		if m.knownBy(t) {
			known = append(known, m)
		}
	}
	if len(known) < optionsMonths {
		return unlearnedWeight
	}
	best, least := 0.0, math.Inf(1)
	for tenths := range 11 {
		w := float64(tenths) / 10
		if e := stats.Mean(squaredErrors(known, func(m mixed) float64 { return m.at(w) })); e < least {
			best, least = w, e
		}
	}
	return best
}

func squaredErrors(months []mixed, forecast func(mixed) float64) []float64 {
	out := make([]float64, len(months))
	for i, m := range months {
		out[i] = math.Pow(forecast(m)-m.outcome, 2)
	}
	return out
}

// compare scores forecasts against those of the base method.
func compare(asset string, months []mixed) (OptionsTest, error) {
	if len(months) == 0 {
		return OptionsTest{}, fmt.Errorf("options on %s: there are no months to score", asset)
	}
	base := squaredErrors(months, func(m mixed) float64 { return m.base })
	rSquared := func(forecast func(mixed) float64) float64 {
		return 1 - stats.Mean(squaredErrors(months, forecast))/stats.Mean(base)
	}
	advantage := squaredErrors(months, mixed.mix)
	for i := range advantage {
		advantage[i] = base[i] - advantage[i]
	}
	resampling, err := stats.NewBootstrap(12, 4999, seed)
	if err != nil {
		return OptionsTest{}, err
	}
	p, err := resampling.MeanAbovePValue(advantage)
	if err != nil {
		return OptionsTest{}, fmt.Errorf("options on %s: %w", asset, err)
	}
	return OptionsTest{
		Asset: asset, From: months[0].month.String(), To: months[len(months)-1].month.String(), Months: len(months),
		RSquared: rSquared(mixed.mix), PValue: p,
		Alone:       rSquared(func(m mixed) float64 { return m.options }),
		Uncorrected: rSquared(func(m mixed) float64 { return m.implied }),
	}, nil
}
