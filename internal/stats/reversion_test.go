package stats_test

import (
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

func autoregressive(rng *rand.Rand, n int, rho float64) []float64 {
	x := make([]float64, n)
	for i := 1; i < n; i++ {
		x[i] = rho*x[i-1] + rng.NormFloat64()
	}
	return x
}

func measure(t *testing.T, x []float64) stats.Reversion {
	t.Helper()
	r, err := stats.MeasureReversion(x)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// The earlier version of this app reported half-lives of a few months for data like this.
func TestRandomWalkIsRarelyCalledReverting(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	for _, n := range []int{60, 240} {
		const trials = 1000
		called := 0
		for range trials {
			if _, ok := measure(t, autoregressive(rng, n, 1)).HalfLife(); ok {
				called++
			}
		}
		if rate := float64(called) / trials; rate > 0.075 {
			t.Errorf("%d months of a random walk were called reverting %.1f%% of the time", n, rate*100)
		}
	}
}

func TestPersistenceIsNearlyUnbiased(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 2))
	const trials = 1000
	sum := 0.0
	for range trials {
		sum += measure(t, autoregressive(rng, 120, 0.9)).Persistence() / trials
	}
	near(t, "average persistence", sum, 0.9, 0.012) // uncorrected it would be about 0.87
}

func TestHalfLifeOfARevertingSeries(t *testing.T) {
	x := autoregressive(rand.New(rand.NewPCG(3, 3)), 5000, 0.9)
	got, ok := measure(t, x).HalfLife()
	if !ok {
		t.Fatal("a reverting series was called a random walk")
	}
	near(t, "half-life", got, 6.58, 1) // ln ½ / ln 0.9
}

func TestReversionNeedsData(t *testing.T) {
	if _, err := stats.MeasureReversion(make([]float64, 10)); err == nil {
		t.Error("ten values were enough")
	}
	if _, err := stats.MeasureReversion(make([]float64, 100)); err == nil {
		t.Error("a constant series was measured")
	}
}
