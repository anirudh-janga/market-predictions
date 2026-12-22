package evidence

import (
	"context"
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Confirm scores the holdout: forecasts made after the development cut-off. It takes the
// finished development report, whose interval factors and frequencies it must use, and
// refuses one that already has a holdout. It cannot know about results that were thrown
// away: the caller must save the confirmed report over the development one, so that a
// second look is refused.
func Confirm(ctx context.Context, src study.Source, development Report) (Report, error) {
	out := development
	out.Findings = slices.Clone(development.Findings)
	for _, f := range out.Findings {
		if f.Holdout != nil {
			return Report{}, fmt.Errorf("the holdout of %s was already run", f.Model)
		}
	}
	all, err := trials(french.Sorts())
	if err != nil {
		return Report{}, err
	}
	for _, t := range all {
		for _, h := range domain.Horizons() {
			if err := t.confirm(ctx, src, h, out.Findings); err != nil {
				return Report{}, fmt.Errorf("confirm %s at %s: %w", t.study, h, err)
			}
		}
	}
	if err := addPremiumTests(ctx, src, out.Findings); err != nil {
		return Report{}, err
	}
	market, err := src.Series(ctx, french.FactorSeries("us", "mkt-rf"))
	if err != nil {
		return Report{}, err
	}
	_, last := market.Span()
	out.DataThrough = last.String()
	return out, nil
}

// confirm fills in the holdout of the trial's findings.
func (t trial) confirm(ctx context.Context, src study.Source, h domain.Horizon, findings []Finding) error {
	history, err := t.history(ctx, src, h)
	if err != nil {
		return err
	}
	tracks, err := t.tracks(ctx, history, domain.MonthOf(9999, 12))
	if err != nil {
		return err
	}
	for _, track := range tracks {
		i := slices.IndexFunc(findings, func(f Finding) bool { return f.Model == track.Name() && f.Years == h.Years() })
		if i < 0 {
			return fmt.Errorf("%s has no development result", track.Name())
		}
		if findings[i].Holdout, err = holdout(track, h, findings[i].Development); err != nil {
			return err
		}
	}
	return nil
}

func holdout(track backtest.Track, h domain.Horizon, d Development) (*Holdout, error) {
	late, err := track.MadeFrom(developmentEnd().Add(1))
	if err != nil {
		return nil, err
	}
	skill, err := late.Skill(h, seed)
	if err != nil {
		return nil, err
	}
	own, reference := late.Brier(d.IntervalFactor, d.BeatRate)
	return &Holdout{
		Months: skill.Months(), Blocks: skill.Blocks(), RSquared: skill.RSquared(), PValue: skill.PValue(),
		Coverage: late.Coverage(intervalLevel(), d.IntervalFactor), Brier: own, BrierReference: reference,
	}, nil
}

// premium holds what the registration fixes for one sort beyond its forecasts.
type premium struct {
	sort   string
	cost   float64 // assumed yearly cost of holding the favoured deciles
	factor string  // the regional factor that replicates it, or empty
}

func premiums() []premium {
	return []premium{
		{"value", 0.006, "hml"}, {"profitability", 0.004, "rmw"}, {"investment", 0.012, "cma"},
		{"momentum", 0.030, "wml"}, {"variance", 0.006, ""}, {"beta", 0.006, ""},
	}
}

// addPremiumTests adds the economic test and the replication abroad, which do not depend
// on the horizon.
func addPremiumTests(ctx context.Context, src study.Source, findings []Finding) error {
	var returns [][]float64
	var ratios []float64
	for _, p := range premiums() {
		r, err := p.netExcess(ctx, src)
		if err != nil {
			return fmt.Errorf("economic test of %s: %w", p.sort, err)
		}
		ratio, err := stats.SharpeRatio(r)
		if err != nil {
			return fmt.Errorf("economic test of %s: %w", p.sort, err)
		}
		returns, ratios = append(returns, r), append(ratios, ratio)
	}
	for i, p := range premiums() {
		deflated, err := stats.DeflatedSharpe(returns[i], ratios)
		if err != nil {
			return fmt.Errorf("economic test of %s: %w", p.sort, err)
		}
		abroad, err := p.replicate(ctx, src)
		if err != nil {
			return fmt.Errorf("replication of %s: %w", p.sort, err)
		}
		for j := range findings {
			if findings[j].Model != sortNames()[p.sort] {
				continue
			}
			findings[j].Replication = abroad
			findings[j].Economics = &Economics{
				Months: len(returns[i]), AnnualCost: p.cost, AnnualExcess: 12 * stats.Mean(returns[i]),
				SharpeRatio: ratios[i] * math.Sqrt(12), DeflatedSharpe: deflated,
			}
		}
	}
	return nil
}

// netExcess returns the monthly return, beyond the market and after costs, of an equal
// holding of the three deciles expected to do best, over the holdout.
func (p premium) netExcess(ctx context.Context, src study.Source) ([]float64, error) {
	names := []string{french.FactorSeries("us", "mkt-rf"), french.FactorSeries("us", "rf")}
	for d := 1; d <= 10; d++ {
		if study.DecileScore(p.sort, d) > 0.5 {
			names = append(names, french.DecileSeries(p.sort, d))
		}
	}
	library, last, err := library(ctx, src, names)
	if err != nil {
		return nil, err
	}
	first := developmentEnd().Add(2) // the first holdout forecast is made at the end of the month before
	reader, n := library.AsOf(last.End()), last.Sub(first)+1
	market, ok := study.MarketReturns(reader, last, n)
	if !ok {
		return nil, fmt.Errorf("market returns are missing after %s", first)
	}
	out := make([]float64, n)
	held := names[2:]
	for _, name := range held {
		returns, ok := reader.Window(name, last, n)
		if !ok {
			return nil, fmt.Errorf("%s has gaps after %s", name, first)
		}
		for i, r := range returns {
			out[i] += r / float64(len(held))
		}
	}
	for i := range out {
		out[i] -= market[i] + p.cost/12
	}
	return out, nil
}

// library loads series and returns the last month that all of them reach.
func library(ctx context.Context, src study.Source, names []string) (timeline.Library, domain.Month, error) {
	var last domain.Month
	series := make([]timeline.Series, len(names))
	for i, name := range names {
		s, err := src.Series(ctx, name)
		if err != nil {
			return timeline.Library{}, last, err
		}
		if _, end := s.Span(); i == 0 || end.Sub(last) < 0 {
			last = end
		}
		series[i] = s
	}
	l, err := timeline.NewLibrary(series...)
	return l, last, err
}

// replicate tests the long-short premium outside the US, or returns nil for a sort with no
// published regional factor.
func (p premium) replicate(ctx context.Context, src study.Source) (*Replication, error) {
	if p.factor == "" {
		return nil, nil
	}
	monthly := map[domain.Month][]float64{}
	var first, last domain.Month
	for i, region := range french.Regions() {
		s, err := src.Series(ctx, french.FactorSeries(region, p.factor))
		if err != nil {
			return nil, err
		}
		a, b := s.Span()
		view := s.AsOf(b.End())
		for m := a; m.Sub(b) <= 0; m = m.Add(1) {
			if r, ok := view.At(m); ok {
				monthly[m] = append(monthly[m], r)
			}
		}
		if i == 0 || a.Sub(first) < 0 {
			first = a
		}
		if i == 0 || b.Sub(last) > 0 {
			last = b
		}
	}
	var returns []float64
	for m := first; m.Sub(last) <= 0; m = m.Add(1) {
		if len(monthly[m]) > 0 {
			returns = append(returns, stats.Mean(monthly[m]))
		}
	}
	const lags = 12
	pValue, err := stats.MeanAbovePValue(returns, lags)
	if err != nil {
		return nil, err
	}
	return &Replication{Months: len(returns), AnnualMean: 12 * stats.Mean(returns), PValue: pValue}, nil
}
