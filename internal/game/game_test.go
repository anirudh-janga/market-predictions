package game_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/game"
)

var start = domain.MonthOf(1900, time.January)

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if !(math.Abs(got-want) <= 1e-12) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

// One forecaster always says 0 and the other 1. The opponent sees the weights and picks
// the outcome that hurts most. Following the leader would lose nearly every round; Hedge
// is guaranteed to stay within about √(2·n·ln 2) of the better forecaster.
func TestHedgeHoldsItsGuaranteeAgainstAnOpponent(t *testing.T) {
	const n = 1000
	var past []game.Round
	mixed, single := 0.0, []float64{0, 0}
	w := game.EqualWeights(2)
	for i := range n {
		outcome := 1.0
		if w[1] > 0.5 {
			outcome = 0
		}
		forecasts := []float64{0, 1}
		mixed += math.Pow(game.Mix(w, forecasts)-outcome, 2)
		for j, f := range forecasts {
			single[j] += math.Abs(f - outcome) // the square is the same for 0 and 1
		}
		past = append(past, game.NewRound(start.Add(i), forecasts, outcome))
		var err error
		if w, err = (game.Hedge{}).Weigh(past); err != nil {
			t.Fatal(err)
		}
	}
	bound := math.Sqrt(2*n*math.Ln2) + math.Sqrt(math.Ln2/8)
	if regret := mixed - slices.Min(single); regret > bound {
		t.Errorf("regret %.1f exceeds the guarantee of %.1f", regret, bound)
	}
}

func TestHedgeFollowsTheBetterForecaster(t *testing.T) {
	var past []game.Round
	for i := range 500 {
		past = append(past, game.NewRound(start.Add(i), []float64{0, 1}, 0.1))
	}
	w, err := game.Hedge{}.Weigh(past)
	if err != nil {
		t.Fatal(err)
	}
	if w[0] < 0.99 {
		t.Errorf("weights = %v, want nearly all on the first", w)
	}
}

// The first forecaster is right for three decades and badly wrong in one. Lowest average
// error would favour it; smallest worst regret divides the weight.
func TestMinimaxRegretGuardsAgainstOneBadDecade(t *testing.T) {
	var past []game.Round
	for i := range 480 {
		outcome := 0.0
		if i >= 360 {
			outcome = 1
		}
		past = append(past, game.NewRound(start.Add(i), []float64{0, 1}, outcome))
	}
	w, err := game.MinimaxRegret{}.Weigh(past)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "weight of the first", w[0], 0.5)
}

func TestMinimaxRegretPicksADominantForecaster(t *testing.T) {
	var past []game.Round
	for i := range 240 {
		past = append(past, game.NewRound(start.Add(i), []float64{0, 1, 5}, 1))
	}
	w, err := game.MinimaxRegret{}.Weigh(past)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "weight of the one always right", w[1], 1)
}

// One wild month after a full decade must not decide the weights by itself.
func TestMinimaxRegretDoesNotTreatAMonthAsADecade(t *testing.T) {
	var past []game.Round
	for i := range 120 {
		past = append(past, game.NewRound(start.Add(i), []float64{0, 1}, 0))
	}
	past = append(past, game.NewRound(start.Add(120), []float64{0, 1}, 1))
	w, err := game.MinimaxRegret{}.Weigh(past)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "weight of the first", w[0], 1)
}

func TestReplicatorShares(t *testing.T) {
	got := game.ReplicatorShares([]float64{0, math.Log(3)})
	near(t, "share of the slower", got[0], 0.25)
	near(t, "share of the faster", got[1], 0.75)
	for _, s := range game.ReplicatorShares([]float64{2000, 2000}) {
		near(t, "share after huge growth", s, 0.5)
	}
}

func TestUnusableRoundsAreRejected(t *testing.T) {
	a, b := game.NewRound(start, []float64{1, 2}, 0), game.NewRound(start.Add(1), []float64{1}, 0)
	for name, past := range map[string][]game.Round{
		"none": nil, "changing forecasters": {a, b}, "out of order": {game.NewRound(start.Add(5), []float64{1, 2}, 0), a},
	} {
		if _, err := (game.Hedge{}).Weigh(past); err == nil {
			t.Errorf("%s: accepted by Hedge", name)
		}
		if _, err := (game.MinimaxRegret{}).Weigh(past); err == nil {
			t.Errorf("%s: accepted by MinimaxRegret", name)
		}
	}
}
