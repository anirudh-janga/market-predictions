package evidence

import (
	"context"
	"fmt"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/series"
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
	for _, t := range trials() {
		for _, h := range domain.Horizons() {
			if err := t.confirm(ctx, src, h, out.Findings); err != nil {
				return Report{}, fmt.Errorf("confirm %s at %s: %w", t.study, h, err)
			}
		}
	}
	for _, h := range domain.Horizons() {
		if err := out.addRanges(ctx, src, h); err != nil {
			return Report{}, err
		}
	}
	market, err := src.Series(ctx, series.MarketExcess)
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
		i := slices.IndexFunc(findings, func(f Finding) bool { return f.Model == track.Name() && f.Months == h.Months() })
		if i < 0 {
			return fmt.Errorf("%s has no development result", track.Name())
		}
		if !findings[i].promising() {
			continue // the holdout is spent only on what passed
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

// library loads series and returns the last month that all of them reach.
func library(ctx context.Context, src study.Source, names []timeline.Name) (timeline.Library, domain.Month, error) {
	var last domain.Month
	all := make([]timeline.Series, len(names))
	for i, name := range names {
		s, err := src.Series(ctx, name)
		if err != nil {
			return timeline.Library{}, last, err
		}
		if _, end := s.Span(); i == 0 || end.Sub(last) < 0 {
			last = end
		}
		all[i] = s
	}
	l, err := timeline.NewLibrary(all...)
	return l, last, err
}
