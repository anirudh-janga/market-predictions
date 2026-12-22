package chaos_test

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/chaos"
)

func near(t *testing.T, name string, got, want, tolerance float64) {
	t.Helper()
	if !(math.Abs(got-want) <= tolerance) {
		t.Errorf("%s = %.3f, want %.3f ± %.3f", name, got, want, tolerance)
	}
}

func noise(n int, seed uint64) []float64 {
	rng := rand.New(rand.NewPCG(seed, 0))
	x := make([]float64, n)
	for i := range x {
		x[i] = rng.NormFloat64()
	}
	return x
}

// logistic is the map x → 4x(1−x), whose Lyapunov exponent is exactly ln 2.
func logistic(n int) []float64 {
	x := make([]float64, n)
	x[0] = 0.3
	for i := 1; i < n; i++ {
		x[i] = 4 * x[i-1] * (1 - x[i-1])
	}
	return x
}

// fractionalNoise has long memory with Hurst exponent d + 0.5, from the moving-average
// form of (1−L)^−d.
func fractionalNoise(n int, d float64, seed uint64) []float64 {
	const memory = 2000
	weights := make([]float64, memory)
	weights[0] = 1
	for k := 1; k < memory; k++ {
		weights[k] = weights[k-1] * (float64(k) - 1 + d) / float64(k)
	}
	shocks, x := noise(n+memory, seed), make([]float64, n)
	for i := range x {
		for k, w := range weights {
			x[i] += w * shocks[i+memory-k]
		}
	}
	return x
}

func embed(t *testing.T, x []float64, dim, theiler int) chaos.Embedding {
	t.Helper()
	e, err := chaos.Embed(x, dim, theiler)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestLyapunovOfLogisticMap(t *testing.T) {
	got, err := embed(t, logistic(3000), 2, 10).LyapunovExponent(5)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "exponent", got, math.Ln2, 0.07)
}

func TestLyapunovOfCycleIsNotPositive(t *testing.T) {
	x := make([]float64, 1500)
	for i := range x {
		x[i] = math.Sin(float64(i) * 0.7)
	}
	got, err := embed(t, x, 3, 20).LyapunovExponent(10)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "exponent", got, 0, 0.02)
}

func TestDFARecoversKnownMemory(t *testing.T) {
	boxes := []int{16, 32, 64, 128, 256}
	for _, d := range []float64{-0.2, 0, 0.3} {
		got, err := chaos.DFAExponent(fractionalNoise(8000, d, 7), boxes)
		if err != nil {
			t.Fatal(err)
		}
		near(t, "exponent", got, d+0.5, 0.06)
	}
}

func TestPermutationEntropyExtremes(t *testing.T) {
	random, err := chaos.PermutationEntropy(noise(5000, 1), 4)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "entropy of noise", random, 1, 0.01)
	rising, err := chaos.PermutationEntropy([]float64{1, 2, 3, 4, 5, 6}, 3)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "entropy of a rising series", rising, 0, 0)
}

func TestSurrogatesKeepValuesAndCorrelation(t *testing.T) {
	x := noise(1000, 2)
	for i := 1; i < len(x); i++ {
		x[i] += 0.7 * x[i-1]
	}
	gen, err := chaos.NewSurrogates(x, 3)
	if err != nil {
		t.Fatal(err)
	}
	s := gen.Next()
	if slices.Equal(s, x) {
		t.Fatal("the surrogate is the original")
	}
	near(t, "lag-1 correlation", lagOne(s), lagOne(x), 0.03)
	slices.Sort(s)
	if !slices.Equal(s, slices.Sorted(slices.Values(x))) {
		t.Error("the surrogate has different values")
	}
}

func lagOne(x []float64) float64 {
	num, den := 0.0, 0.0
	for i := 1; i < len(x); i++ {
		num += x[i] * x[i-1]
		den += x[i] * x[i]
	}
	return num / den
}

// The whole procedure must find structure in a chaotic map and none in noise.
func TestSurrogateTestSeparatesChaosFromNoise(t *testing.T) {
	if p := surrogateTest(t, logistic(400)); p > 0.05 {
		t.Errorf("chaotic map: p = %.2f, want below 0.05", p)
	}
	rejected := 0
	for seed := range uint64(10) {
		if surrogateTest(t, noise(200, seed+100)) <= 0.05 {
			rejected++
		}
	}
	if rejected > 3 {
		t.Errorf("structure was claimed in %d of 10 noise series", rejected)
	}
}

func surrogateTest(t *testing.T, x []float64) float64 {
	t.Helper()
	gen, err := chaos.NewSurrogates(x, 5)
	if err != nil {
		t.Fatal(err)
	}
	fake := make([]float64, 39)
	for i := range fake {
		fake[i] = predictionError(t, gen.Next())
	}
	p, err := chaos.LowerRankPValue(predictionError(t, x), fake)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func predictionError(t *testing.T, x []float64) float64 {
	t.Helper()
	got, err := embed(t, x, 3, 12).PredictionError(10)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestUnusableInputIsRejected(t *testing.T) {
	if _, err := chaos.Embed(noise(10, 1), 3, 12); err == nil {
		t.Error("ten values were embedded")
	}
	if _, err := embed(t, noise(100, 1), 2, 5).PredictionError(0); err == nil {
		t.Error("zero neighbours were accepted")
	}
	if _, err := chaos.DFAExponent(make([]float64, 100), []int{8, 16}); err == nil {
		t.Error("a constant series was given a memory exponent")
	}
	if _, err := chaos.PermutationEntropy(noise(3, 1), 4); err == nil {
		t.Error("three values were enough for order four")
	}
}

func TestMissingValuesAreNotTurnedIntoNumbers(t *testing.T) {
	x := noise(100, 1)
	x[50] = math.NaN()
	if _, err := chaos.Embed(x, 2, 5); err == nil {
		t.Error("Embed accepted NaN")
	}
	if _, err := chaos.NewSurrogates(x, 1); err == nil {
		t.Error("NewSurrogates accepted NaN")
	}
	if _, err := chaos.PermutationEntropy(x, 3); err == nil {
		t.Error("PermutationEntropy accepted NaN")
	}
	if _, err := chaos.DFAExponent(x, []int{8, 16}); err == nil {
		t.Error("DFAExponent accepted NaN")
	}
	if _, err := chaos.LowerRankPValue(math.NaN(), []float64{1, 2}); err == nil {
		t.Error("NaN was ranked against surrogates")
	}
}
