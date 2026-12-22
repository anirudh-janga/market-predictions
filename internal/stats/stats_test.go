package stats_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/stats"
)

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tolerance) {
		t.Errorf("%s = %v, want %v ± %v", name, got, want, tolerance)
	}
}

func TestDescriptives(t *testing.T) {
	x := []float64{4, 1, 3, 2}
	near(t, "mean", stats.Mean(x), 2.5, 1e-12)
	near(t, "standard deviation", stats.StdDev(x), math.Sqrt(5.0/3), 1e-12)
	near(t, "median", stats.Quantile(x, 0.5), 2.5, 1e-12)
	near(t, "maximum", stats.Quantile(x, 1), 4, 0)
	near(t, "normal cdf", stats.NormalCDF(1.959964), 0.975, 1e-6)
	near(t, "normal quantile", stats.NormalQuantile(0.9), 1.281552, 1e-6)
}

func TestFitLine(t *testing.T) {
	l, err := stats.FitLine([]float64{0, 1, 2}, []float64{1, 3, 5})
	if err != nil {
		t.Fatal(err)
	}
	near(t, "slope", l.Slope(), 2, 1e-12)
	near(t, "prediction", l.At(10), 21, 1e-12)
	if _, err := stats.FitLine([]float64{1, 1}, []float64{1, 2}); err == nil {
		t.Error("a slope was fitted to a constant x")
	}
}

func TestHolm(t *testing.T) {
	got := stats.Holm([]float64{0.04, 0.01, 0.03})
	for i, want := range []float64{0.06, 0.03, 0.06} {
		near(t, "adjusted p", got[i], want, 1e-12)
	}
}

// autocorrelated returns a zero-mean moving sum, like overlapping yearly outcomes.
func autocorrelated(rng *rand.Rand, n, overlap int) []float64 {
	shocks := make([]float64, n+overlap)
	for i := range shocks {
		shocks[i] = rng.NormFloat64()
	}
	out := make([]float64, n)
	for i := range out {
		for _, s := range shocks[i : i+overlap] {
			out[i] += s
		}
	}
	return out
}

// Under the null a 5% test should reject about 5% of the time. Ignoring the overlap would
// reject about a third of the time.
func TestBootstrapSizeWithOverlappingOutcomes(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	const trials = 400
	rejected := 0
	for i := range trials {
		b, err := stats.NewBootstrap(12, 299, uint64(i))
		if err != nil {
			t.Fatal(err)
		}
		p, err := b.MeanAbovePValue(autocorrelated(rng, 480, 12))
		if err != nil {
			t.Fatal(err)
		}
		if p < 0.05 {
			rejected++
		}
	}
	if rate := float64(rejected) / trials; rate > 0.11 {
		t.Errorf("rejected a true null %.1f%% of the time", rate*100)
	}
}

func TestPValuesDetectARealMean(t *testing.T) {
	x := autocorrelated(rand.New(rand.NewPCG(3, 4)), 480, 12)
	for i := range x {
		x[i] += 6
	}
	b, err := stats.NewBootstrap(12, 999, 1)
	if err != nil {
		t.Fatal(err)
	}
	p, err := b.MeanAbovePValue(x)
	if err != nil || p > 0.01 {
		t.Errorf("bootstrap p = %v, %v", p, err)
	}
	p, err = stats.MeanAbovePValue(x, 12)
	if err != nil || p > 0.01 {
		t.Errorf("Newey-West p = %v, %v", p, err)
	}
}

// With no lags the statistic is the ordinary z-statistic using the population variance.
func TestNeweyWestWithoutLags(t *testing.T) {
	p, err := stats.MeanAbovePValue([]float64{1, 3}, 0)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "p", p, 1-stats.NormalCDF(2*math.Sqrt2), 1e-12)
}

func TestDegenerateInputIsRejected(t *testing.T) {
	if _, err := stats.NewBootstrap(0, 10, 1); err == nil {
		t.Error("a block of zero was accepted")
	}
	b, err := stats.NewBootstrap(2, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.MeanAbovePValue([]float64{1, 2, 3}); err == nil {
		t.Error("a p-value was given for fewer than two blocks")
	}
	// The mean of these is not exactly 0.1, so their computed variance is not zero.
	constant := []float64{0.1, 0.1, 0.1, 0.1, 0.1, 0.1}
	if _, err := b.MeanAbovePValue(constant); err == nil {
		t.Error("a bootstrap p-value was given for a constant")
	}
	if _, err := stats.MeanAbovePValue(constant, 0); err == nil {
		t.Error("a Newey-West p-value was given for a constant")
	}
	if _, err := stats.FitLine(constant, []float64{1, 2, 3, 4, 5, 6}); err == nil {
		t.Error("a slope was fitted to a constant")
	}
	if _, err := stats.MeanAbovePValue([]float64{1, 2, 3}, 12); err == nil {
		t.Error("twelve lags were accepted for three values")
	}
}
