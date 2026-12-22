package stats

import (
	"fmt"
	"math/rand/v2"
)

// Bootstrap draws circular blocks of consecutive values, which keeps the autocorrelation
// within a block. Build one with NewBootstrap.
type Bootstrap struct {
	block, resamples int
	rng              *rand.Rand
}

// NewBootstrap returns a bootstrap that is reproducible for a given seed.
func NewBootstrap(block, resamples int, seed uint64) (*Bootstrap, error) {
	if block < 1 || resamples < 1 {
		return nil, fmt.Errorf("block %d and resamples %d must be positive", block, resamples)
	}
	return &Bootstrap{block, resamples, rand.New(rand.NewPCG(seed, 0))}, nil
}

// MeanAbovePValue returns the one-sided p-value of the null that the mean of x is at most
// zero. Resampled means are recentred on the observed mean to impose the null.
func (b *Bootstrap) MeanAbovePValue(x []float64) (float64, error) {
	// With a single block every resample is the whole series, and any mean looks certain.
	if len(x) < 2*b.block {
		return 0, fmt.Errorf("%d values are too few for blocks of %d", len(x), b.block)
	}
	if !varies(x) {
		return 0, fmt.Errorf("the values do not vary")
	}
	observed := Mean(x)
	sums := circularBlockSums(x, b.block)
	atLeast := 0
	for range b.resamples {
		if b.resampledMean(x, sums)-observed >= observed {
			atLeast++
		}
	}
	return float64(1+atLeast) / float64(1+b.resamples), nil
}

// resampledMean draws whole blocks and then a shorter one to reach exactly len(x) values.
func (b *Bootstrap) resampledMean(x, sums []float64) float64 {
	n, total, drawn := len(x), 0.0, 0
	for ; drawn+b.block <= n; drawn += b.block {
		total += sums[b.rng.IntN(n)]
	}
	start := b.rng.IntN(n)
	for i := range n - drawn {
		total += x[(start+i)%n]
	}
	return total / float64(n)
}

// circularBlockSums returns, for each start, the sum of the block beginning there and
// wrapping past the end.
func circularBlockSums(x []float64, block int) []float64 {
	n := len(x)
	sums := make([]float64, n)
	for i := range block {
		sums[0] += x[i%n]
	}
	for s := 1; s < n; s++ {
		sums[s] = sums[s-1] - x[s-1] + x[(s-1+block)%n]
	}
	return sums
}
