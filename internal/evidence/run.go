package evidence

import (
	"context"
	"fmt"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/game"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
)

// seed makes the resampling reproducible.
const seed = 20261222

const (
	firstForecastMonths = 120
	overfitBlocks       = 10
)

func developmentEnd() domain.Month { return domain.MonthOf(2006, time.December) }

// intervalLevel is the probability that published intervals should hold.
func intervalLevel() domain.Probability {
	p, _ := domain.NewProbability(0.8) // a constant within range
	return p
}

// Develop runs every registered model on outcomes that ended by the development cut-off.
// It never computes a score for a later outcome.
func Develop(ctx context.Context, src study.Source) (Report, error) {
	var out Report
	all, err := trials(french.Sorts())
	if err != nil {
		return Report{}, err
	}
	for _, t := range all {
		for _, h := range domain.Horizons() {
			findings, err := t.develop(ctx, src, h)
			if err != nil {
				return Report{}, fmt.Errorf("develop %s at %s: %w", t.study, h, err)
			}
			out.Findings = append(out.Findings, findings...)
		}
	}
	correctForMultiplicity(out.Findings)
	structure, err := testNonlinearity(ctx, src, developmentEnd())
	if err != nil {
		return Report{}, err
	}
	out.Nonlinear = &structure
	out.DataThrough = developmentEnd().String()
	return out, nil
}

func (t trial) develop(ctx context.Context, src study.Source, h domain.Horizon) ([]Finding, error) {
	history, err := t.history(ctx, src, h)
	if err != nil {
		return nil, err
	}
	tracks, err := t.tracks(ctx, history, developmentEnd())
	if err != nil {
		return nil, err
	}
	out := make([]Finding, len(tracks))
	for i, track := range tracks {
		skill, err := track.Skill(h, seed)
		if err != nil {
			return nil, err
		}
		out[i] = Finding{Study: t.study, Model: track.Name(), Years: h.Years(), Development: Development{
			Months: skill.Months(), Blocks: skill.Blocks(), RSquared: skill.RSquared(), PValue: skill.PValue(),
			IntervalFactor: track.IntervalFactor(intervalLevel()), BeatRate: track.BeatRate(),
		}}
	}
	for i, m := range t.models {
		p, err := t.overfitProbability(ctx, history, m)
		if err != nil {
			return nil, err
		}
		out[i].Development.OverfitProbability = &p
	}
	return out, nil
}

func (t trial) history(ctx context.Context, src study.Source, h domain.Horizon) (model.History, error) {
	s, err := t.build(ctx, src, h)
	if err != nil {
		return model.History{}, err
	}
	return s.History()
}

// tracks walks each model forward, and then combines them if the trial asks for it. The
// combinations follow the models in the order registered.
func (t trial) tracks(ctx context.Context, h model.History, endedBy domain.Month) ([]backtest.Track, error) {
	var out []backtest.Track
	for _, m := range t.models {
		track, err := backtest.Walk(ctx, h, m, t.baseline, firstForecastMonths, endedBy)
		if err != nil {
			return nil, err
		}
		out = append(out, track)
	}
	if !t.combine {
		return out, nil
	}
	base, err := backtest.Walk(ctx, h, t.baseline, t.baseline, firstForecastMonths, endedBy)
	if err != nil {
		return nil, err
	}
	components := append([]backtest.Track{base}, out...)
	for _, w := range []backtest.Weigher{backtest.Equal{}, game.Hedge{}, game.MinimaxRegret{}} {
		mixed, err := backtest.Combine(w, components...)
		if err != nil {
			return nil, err
		}
		out = append(out, mixed)
	}
	return out, nil
}

// overfitProbability compares the settings of a tuned model on development data.
func (t trial) overfitProbability(ctx context.Context, h model.History, m model.Model) (float64, error) {
	tuned, ok := m.(interface{ Candidates() []model.Model })
	if !ok {
		return 0, fmt.Errorf("%s has no settings to compare", m.Name())
	}
	var errors [][]float64
	for _, c := range tuned.Candidates() {
		track, err := backtest.Walk(ctx, h, c, t.baseline, firstForecastMonths, developmentEnd())
		if err != nil {
			return 0, err
		}
		errors = append(errors, track.MonthlyErrors())
	}
	return stats.OverfitProbability(errors, overfitBlocks)
}

// correctForMultiplicity applies Holm's correction within each study.
func correctForMultiplicity(findings []Finding) {
	byStudy := map[string][]int{}
	for i, f := range findings {
		byStudy[f.Study] = append(byStudy[f.Study], i)
	}
	for _, members := range byStudy {
		p := make([]float64, len(members))
		for j, i := range members {
			p[j] = findings[i].Development.PValue
		}
		for j, adjusted := range stats.Holm(p) {
			findings[members[j]].Development.HolmPValue = adjusted
		}
	}
}
