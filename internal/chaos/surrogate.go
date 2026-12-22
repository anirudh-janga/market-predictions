package chaos

import (
	"fmt"
	"math/cmplx"
	"math/rand/v2"
	"slices"

	"gonum.org/v1/gonum/dsp/fourier"
)

// maxIterations bounds the refinement, which normally settles in well under this.
const maxIterations = 200

// Surrogates generates random series with the same values and nearly the same
// autocorrelation as an original, and nothing else in common with it. An estimate that is
// no different on surrogates shows nothing beyond linear correlation. The method is IAAFT
// (Schreiber and Schmitz, 1996).
type Surrogates struct {
	original, sorted []float64
	amplitudes       []float64
	fft              *fourier.FFT
	rng              *rand.Rand
}

// NewSurrogates prepares to imitate x. Results are reproducible for a given seed.
func NewSurrogates(x []float64, seed uint64) (*Surrogates, error) {
	if len(x) < 8 {
		return nil, fmt.Errorf("%d values are too few to imitate", len(x))
	}
	if err := checkFinite(x); err != nil {
		return nil, err
	}
	s := &Surrogates{
		original: slices.Clone(x),
		sorted:   slices.Sorted(slices.Values(x)),
		fft:      fourier.NewFFT(len(x)),
		rng:      rand.New(rand.NewPCG(seed, 0)),
	}
	for _, c := range s.fft.Coefficients(nil, x) {
		s.amplitudes = append(s.amplitudes, cmplx.Abs(c))
	}
	return s, nil
}

// Next returns a new surrogate. It alternates between imposing the original's spectrum and
// its exact values until the order of the values stops changing.
func (s *Surrogates) Next() []float64 {
	x := slices.Clone(s.original)
	s.rng.Shuffle(len(x), func(i, j int) { x[i], x[j] = x[j], x[i] })
	var before []int
	for range maxIterations {
		order := rankOrder(s.withOriginalSpectrum(x))
		if slices.Equal(order, before) {
			break
		}
		for rank, i := range order {
			x[i] = s.sorted[rank]
		}
		before = order
	}
	return x
}

func (s *Surrogates) withOriginalSpectrum(x []float64) []float64 {
	coeffs := s.fft.Coefficients(nil, x)
	for i, c := range coeffs {
		if size := cmplx.Abs(c); size > 0 {
			coeffs[i] = c * complex(s.amplitudes[i]/size, 0)
		}
	}
	return s.fft.Sequence(nil, coeffs)
}

// rankOrder returns the positions of the values from smallest to largest.
func rankOrder(x []float64) []int {
	order := make([]int, len(x))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if x[a] < x[b] {
			return -1
		}
		if x[a] > x[b] {
			return 1
		}
		return 0
	})
	return order
}

// LowerRankPValue returns the chance of the observed statistic being this low if it were
// one more surrogate.
func LowerRankPValue(observed float64, surrogates []float64) (float64, error) {
	if len(surrogates) == 0 {
		return 0, fmt.Errorf("there are no surrogates to compare with")
	}
	if err := checkFinite(append([]float64{observed}, surrogates...)); err != nil {
		return 0, fmt.Errorf("compare with surrogates: %w", err)
	}
	low := 1
	for _, s := range surrogates {
		if s <= observed {
			low++
		}
	}
	return float64(low) / float64(len(surrogates)+1), nil
}
