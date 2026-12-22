package backtest_test

import (
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/game"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

// lookback reports how many rounds it was given by putting all weight on the second track
// as soon as it is asked.
type lookback struct{ longest *int }

func (lookback) Name() string { return "lookback" }
func (l lookback) Weigh(past []game.Round) ([]float64, error) {
	*l.longest = max(*l.longest, len(past))
	return []float64{0, 1}, nil
}

func TestCombineUsesOnlyKnownRounds(t *testing.T) {
	h := simulate(t, 500, 0.5, 1)
	a, b := walk(t, h, model.Mean{}), walk(t, h, tilt(t))
	longest := 0
	mixed, err := backtest.Combine(lookback{&longest}, a, b)
	if err != nil {
		t.Fatal(err)
	}
	// Of n monthly forecasts, those made in the last eleven months before the final one, and
	// the final one itself, were still unknown when it was made.
	if want := a.Len() - 12; longest != want {
		t.Errorf("the last forecast saw %d rounds, want %d", longest, want)
	}
	first, last := mixed.Scores()[0], mixed.Scores()[mixed.Len()-1]
	if want := (a.Scores()[0].Forecast().Mean() + b.Scores()[0].Forecast().Mean()) / 2; first.Forecast().Mean() != want {
		t.Errorf("the first forecast is %v, want the equal mix %v", first.Forecast().Mean(), want)
	}
	if want := b.Scores()[b.Len()-1].Forecast(); last.Forecast() != want {
		t.Errorf("the last forecast is %v, want that of the second track %v", last.Forecast(), want)
	}
}

func TestCombineRejectsDifferentStudies(t *testing.T) {
	a, b := walk(t, simulate(t, 400, 0, 1), model.Mean{}), walk(t, simulate(t, 400, 0, 2), model.Mean{})
	if _, err := backtest.Combine(backtest.Equal{}, a, b); err == nil {
		t.Error("tracks with different outcomes were combined")
	}
	if _, err := backtest.Combine(backtest.Equal{}, a); err == nil {
		t.Error("one track was combined with nothing")
	}
}
