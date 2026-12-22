package company

import (
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
)

// How many months of prices the risk of a company is measured on.
const (
	riskMonths    = 60
	minRiskMonths = 24
)

// Risk is how a company's price has moved, from monthly returns.
type Risk struct {
	beta float64
	own  float64 // yearly standard deviation of what the market does not explain
}

// Beta returns how much the price tends to move for each 1% the market moves, drawn a third
// of the way towards 1 because such estimates are noisy (Blume, 1971).
func (r Risk) Beta() float64 { return r.beta }

// Own returns the yearly volatility that is the company's own, not the market's.
func (r Risk) Own() float64 { return r.own }

// Risk measures the company against the US market, over up to five years ending with the
// last month for which market returns are known.
func (s Snapshot) Risk() (Risk, error) {
	last, _, ok := s.reader.Latest(french.FactorSeries("us", "mkt-rf"))
	if !ok {
		return Risk{}, fmt.Errorf("market returns have not been downloaded")
	}
	for n := riskMonths; n >= minRiskMonths; n-- {
		own, okOwn := s.returns(last, n)
		market, okMarket := study.MarketReturns(s.reader, last, n)
		if okOwn && okMarket {
			return measureRisk(own, market)
		}
	}
	return Risk{}, fmt.Errorf("%d months of prices up to %s are needed", minRiskMonths, last)
}

func measureRisk(own, market []float64) (Risk, error) {
	for i, r := range market {
		market[i] = math.Log1p(r)
	}
	line, err := stats.FitLine(market, own)
	if err != nil {
		return Risk{}, err
	}
	rest := make([]float64, len(own))
	for i := range own {
		rest[i] = own[i] - line.At(market[i])
	}
	return Risk{beta: (2*line.Slope() + 1) / 3, own: stats.StdDev(rest) * math.Sqrt(12)}, nil
}

// returns gives the log price returns of the n months ending at last, oldest first.
func (s Snapshot) returns(last domain.Month, n int) ([]float64, bool) {
	out := make([]float64, n)
	for i := range out {
		m := last.Add(i - n + 1)
		now, okNow := s.monthly[m]
		before, okBefore := s.monthly[m.Add(-1)]
		if !okNow || !okBefore {
			return nil, false
		}
		out[i] = math.Log(now / before)
	}
	return out, true
}

// Market is the baseline: what the US market returned over all past periods of a length.
type Market struct {
	horizon      domain.Horizon
	mean, spread float64
}

// NewMarket summarises past outcomes, each the average yearly log return after inflation
// with dividends.
func NewMarket(h domain.Horizon, outcomes []float64) (Market, error) {
	m := Market{horizon: h, mean: stats.Mean(outcomes), spread: stats.StdDev(outcomes)}
	if len(outcomes) < 2 || !(m.spread > 0) {
		return Market{}, fmt.Errorf("the market's past %s returns are missing", h)
	}
	return m, nil
}

// View is what one studied premium says about a company at one horizon.
type View struct {
	rank   Rank
	effect float64
	grade  evidence.Grade
}

// NewView applies a premium to a company. perScore is the yearly return beyond the market
// that the study found for a portfolio with a score of +1; only the share of it that a
// company can be expected to keep is used.
func NewView(r Rank, perScore float64, g evidence.Grade, h domain.Horizon) View {
	return View{r, perScore * r.Score() * kept(r.sort, h), g}
}

// kept returns the share of a portfolio's yearly premium applied to one company that is
// held. The table is fixed in docs/PREREGISTRATION.md; it is a judgement, not an estimate.
func kept(sort string, h domain.Horizon) float64 {
	if sort == "momentum" {
		return map[domain.Horizon]float64{domain.OneYear: 1.0 / 2, domain.ThreeYears: 1.0 / 6, domain.FiveYears: 1.0 / 10}[h]
	}
	return map[domain.Horizon]float64{domain.OneYear: 1, domain.ThreeYears: 0.77, domain.FiveYears: 0.61}[h]
}

// Rank returns the company's place on the characteristic.
func (v View) Rank() Rank { return v.rank }

// Effect returns the yearly return beyond the market that the premium would mean.
func (v View) Effect() float64 { return v.effect }

// Grade returns how strong the evidence for the premium is.
func (v View) Grade() evidence.Grade { return v.grade }

// Outlook is the forecast for a company over one horizon.
type Outlook struct {
	horizon              domain.Horizon
	premium, mean        float64
	spread               float64
	beatsMarket, gains   domain.Probability
	supported, suggested float64
}

// Forecast combines the market's past with the company's own risk and with those views
// that evidence supports, each weighted by its grade as the registration sets out.
//
// The company is assumed to earn the market's return on average over all that could happen.
// High risk is not assumed to pay more: the study of beta found no such reward. A few great
// winners raise an average, so the middling result of a risky share must then be lower, by
// half its extra variance. This is why most single shares have done worse than the market.
func Forecast(m Market, r Risk, views []View) (Outlook, error) {
	var weights, premium, supported, suggested float64
	for _, v := range views {
		w := v.grade.Weight()
		weights += w
		premium += w * v.effect
		supported += w * v.rank.Score()
		suggested += v.rank.Score() / float64(len(views))
	}
	premium /= max(1, weights)
	years := float64(m.horizon.Years())
	own := r.own / math.Sqrt(years)
	drag := (r.own*r.own + (r.beta*r.beta-1)*m.spread*m.spread*years) / 2
	o := Outlook{
		horizon: m.horizon, premium: premium, mean: m.mean + premium - drag,
		spread: math.Hypot(r.beta*m.spread, own), supported: supported / max(1, weights), suggested: suggested,
	}
	var err error
	if o.beatsMarket, err = domain.NewProbability(stats.NormalCDF((premium - drag) / math.Hypot((r.beta-1)*m.spread, own))); err != nil {
		return Outlook{}, fmt.Errorf("forecast: %w", err)
	}
	if o.gains, err = domain.NewProbability(stats.NormalCDF(o.mean / o.spread)); err != nil {
		return Outlook{}, fmt.Errorf("forecast: %w", err)
	}
	return o, nil
}

// Horizon returns how far ahead the forecast looks.
func (o Outlook) Horizon() domain.Horizon { return o.horizon }

// Return returns the middling yearly return after inflation, with dividends.
func (o Outlook) Return() float64 { return math.Expm1(o.mean) }

// Range returns the interval of yearly returns meant to hold the outcome with the given
// probability.
func (o Outlook) Range(level domain.Probability) (domain.Interval, error) {
	half := o.spread * stats.NormalQuantile((1+level.Float())/2)
	return domain.NewInterval(math.Expm1(o.mean-half), math.Expm1(o.mean+half), level)
}

// Gains returns the probability that the share is worth more, after inflation and with
// dividends, at the end.
func (o Outlook) Gains() domain.Probability { return o.gains }

// BeatsMarket returns the probability that it returns more than the US market.
func (o Outlook) BeatsMarket() domain.Probability { return o.beatsMarket }

// SupportedLean returns, from -1 for bearish to +1 for bullish, what the views with evidence
// behind them say. It is 0 when no view has any.
func (o Outlook) SupportedLean() float64 { return o.supported }

// SuggestedLean is the same for all views alike, whether or not evidence supports them.
func (o Outlook) SuggestedLean() float64 { return o.suggested }
