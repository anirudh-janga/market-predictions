package stats_test

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

func random(rng *rand.Rand, n int, mean float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = mean + rng.NormFloat64()
	}
	return out
}

func sharpe(t *testing.T, returns []float64) float64 {
	t.Helper()
	s, err := stats.SharpeRatio(returns)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Of 20 useless strategies the best looks good. Alone it would often pass; deflated it
// should pass a 95% bar about as rarely as the bar promises.
func TestDeflatedSharpeIsNotFooledByTheBestOfMany(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	const trials = 200
	naive, deflated := 0, 0
	for range trials {
		var best, ratios []float64
		for range 20 {
			r := random(rng, 240, 0)
			ratios = append(ratios, sharpe(t, r))
			if ratios[len(ratios)-1] == slices.Max(ratios) {
				best = r
			}
		}
		if pass(t, best, ratios[:1]) {
			naive++
		}
		if pass(t, best, ratios) {
			deflated++
		}
	}
	if naive < trials/3 {
		t.Errorf("without deflation only %d of %d passed; the test has no bite", naive, trials)
	}
	if deflated > trials/10 {
		t.Errorf("%d of %d useless strategies passed", deflated, trials)
	}
}

func pass(t *testing.T, returns, tried []float64) bool {
	t.Helper()
	p, err := stats.DeflatedSharpe(returns, tried)
	if err != nil {
		t.Fatal(err)
	}
	return p > 0.95
}

func TestDeflatedSharpeRecognisesRealMerit(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	good := random(rng, 240, 0.5)
	ratios := []float64{sharpe(t, good)}
	for range 5 {
		ratios = append(ratios, sharpe(t, random(rng, 240, 0)))
	}
	if !pass(t, good, ratios) {
		t.Error("a strategy with a strong true mean did not pass")
	}
}

func TestOverfitProbability(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 3))
	// Settings that differ only by noise: the best in one half is no better than a coin
	// toss in the other. The average of several draws should be near one half.
	total := 0.0
	for range 20 {
		var noise [][]float64
		for range 10 {
			noise = append(noise, random(rng, 200, 0))
		}
		total += overfit(t, noise) / 20
	}
	if total < 0.35 || total > 0.65 {
		t.Errorf("probability for noise = %.2f, want about 0.5", total)
	}
	better := [][]float64{random(rng, 200, 0), random(rng, 200, -2), random(rng, 200, 0)}
	if p := overfit(t, better); p > 0.01 {
		t.Errorf("probability with one truly better setting = %.2f, want 0", p)
	}
}

func overfit(t *testing.T, errors [][]float64) float64 {
	t.Helper()
	p, err := stats.OverfitProbability(errors, 10)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOverfitStatisticsRejectUnusableInput(t *testing.T) {
	if _, err := stats.SharpeRatio([]float64{0.1, 0.1, 0.1}); err == nil {
		t.Error("constant returns have a Sharpe ratio")
	}
	if _, err := stats.OverfitProbability([][]float64{{1, 2, 3, 4}, {1, 2, 3}}, 2); err == nil {
		t.Error("settings with different periods were compared")
	}
	if _, err := stats.OverfitProbability([][]float64{{1, math.NaN()}, {1, 2}}, 2); err == nil {
		t.Error("an undefined error was accepted")
	}
	if _, err := stats.OverfitProbability([][]float64{{1, 2}, {1, 2}}, 3); err == nil {
		t.Error("an odd number of blocks was accepted")
	}
}
