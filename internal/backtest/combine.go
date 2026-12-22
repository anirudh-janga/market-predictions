package backtest

import (
	"fmt"
	"sort"

	"github.com/anirudh-janga/market-predictions/internal/game"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

// minRounds is how many past errors must be known before weights depart from equal. It is
// fixed in docs/PREREGISTRATION.md.
const minRounds = 120

// Weigher sets the weights of several forecasters from their past rounds.
type Weigher interface {
	Name() string
	Weigh(past []game.Round) ([]float64, error)
}

// Equal always gives every forecaster the same weight.
type Equal struct{}

// Name implements Weigher.
func (Equal) Name() string { return "equal-weight" }

// Weigh implements Weigher.
func (Equal) Weigh(past []game.Round) ([]float64, error) {
	if len(past) == 0 {
		return nil, fmt.Errorf("weights need past rounds")
	}
	return game.EqualWeights(past[0].Forecasters()), nil
}

// Combine mixes the forecasts of several tracks of the same outcomes. Each month's weights
// use only rounds whose outcome was public by then.
func Combine(w Weigher, tracks ...Track) (Track, error) {
	if err := checkAligned(tracks); err != nil {
		return Track{}, fmt.Errorf("combine by %s: %w", w.Name(), err)
	}
	rounds := make([]game.Round, tracks[0].Len())
	for i, s := range tracks[0].scores {
		rounds[i] = game.NewRound(s.Origin(), column(tracks, i, model.Forecast.Mean), s.outcome)
	}
	out := Track{name: w.Name(), scores: tracks[0].Scores()}
	weights := game.EqualWeights(len(tracks))
	for i, s := range out.scores {
		known := sort.Search(len(rounds), func(j int) bool { return out.scores[j].Known().Sub(s.Origin()) > 0 })
		if known >= minRounds {
			var err error
			if weights, err = w.Weigh(rounds[:known]); err != nil {
				return Track{}, fmt.Errorf("combine by %s: %s: %w", w.Name(), s.Origin(), err)
			}
		}
		f, err := model.NewForecast(
			game.Mix(weights, column(tracks, i, model.Forecast.Mean)),
			game.Mix(weights, column(tracks, i, model.Forecast.Spread)))
		if err != nil {
			return Track{}, fmt.Errorf("combine by %s: %s: %w", w.Name(), s.Origin(), err)
		}
		out.scores[i].forecast = f
	}
	return out, nil
}

// column returns one figure of each track's i-th forecast.
func column(tracks []Track, i int, figure func(model.Forecast) float64) []float64 {
	out := make([]float64, len(tracks))
	for j, t := range tracks {
		out[j] = figure(t.scores[i].forecast)
	}
	return out
}

func checkAligned(tracks []Track) error {
	if len(tracks) < 2 {
		return fmt.Errorf("at least two tracks are needed")
	}
	for _, t := range tracks[1:] {
		if t.Len() != tracks[0].Len() {
			return fmt.Errorf("%s has %d forecasts and %s has %d", t.name, t.Len(), tracks[0].name, tracks[0].Len())
		}
		for i, s := range t.scores {
			first := tracks[0].scores[i]
			if s.Span != first.Span || s.asset != first.asset || s.outcome != first.outcome {
				return fmt.Errorf("%s and %s forecast different things in %s", t.name, tracks[0].name, s.Origin())
			}
		}
	}
	return nil
}
