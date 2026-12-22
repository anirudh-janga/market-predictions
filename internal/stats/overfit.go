package stats

import (
	"fmt"
	"math"
	"slices"
)

// eulerGamma is the Euler-Mascheroni constant.
const eulerGamma = 0.57721566490153286

// SharpeRatio returns the mean return per unit of standard deviation, per period.
func SharpeRatio(returns []float64) (float64, error) {
	if len(returns) < 2 || !varies(returns) {
		return 0, fmt.Errorf("a Sharpe ratio needs returns that vary, got %d", len(returns))
	}
	return Mean(returns) / StdDev(returns), nil
}

// DeflatedSharpe returns the probability that the true Sharpe ratio of the returns is above
// zero, given that they are the best of several strategies tried (Bailey and López de
// Prado, 2014). It allows for skewed and fat-tailed returns. The Sharpe ratios of all
// strategies tried, these returns included, say how good the best would look by luck.
func DeflatedSharpe(returns, tried []float64) (float64, error) {
	sharpe, err := SharpeRatio(returns)
	if err != nil {
		return 0, err
	}
	if len(tried) == 0 {
		return 0, fmt.Errorf("the strategies tried must include this one")
	}
	skew, kurtosis := shape(returns)
	variance := 1 - skew*sharpe + (kurtosis-1)/4*sharpe*sharpe
	if !(variance > 0) {
		return 0, fmt.Errorf("the returns are too irregular for a deflated Sharpe ratio")
	}
	excess := sharpe - bestByLuck(tried)
	return NormalCDF(excess * math.Sqrt(float64(len(returns)-1)/variance)), nil
}

// bestByLuck returns the Sharpe ratio to expect from the best of these strategies if none
// had any true merit.
func bestByLuck(tried []float64) float64 {
	n := float64(len(tried))
	if n < 2 {
		return 0
	}
	return StdDev(tried) * ((1-eulerGamma)*NormalQuantile(1-1/n) + eulerGamma*NormalQuantile(1-1/(n*math.E)))
}

// shape returns skewness and kurtosis; a normal variable has 0 and 3.
func shape(x []float64) (skew, kurtosis float64) {
	m, n := Mean(x), float64(len(x))
	sd := math.Sqrt(sumSquares(x) / n)
	for _, v := range x {
		z := (v - m) / sd
		skew += z * z * z / n
		kurtosis += z * z * z * z / n
	}
	return skew, kurtosis
}

// OverfitProbability estimates how often choosing the best setting on part of the data
// picks one that does worse than the median setting on the rest (Bailey, Borwein, López de
// Prado and Zhu, 2017). errors holds, for each setting, its error in each period. Time is
// cut into an even number of blocks, and every way of choosing half of them is tried.
func OverfitProbability(errors [][]float64, blocks int) (float64, error) {
	if blocks < 2 || blocks%2 != 0 || blocks > 20 {
		return 0, fmt.Errorf("blocks must be even and from 2 to 20, not %d", blocks)
	}
	if len(errors) < 2 {
		return 0, fmt.Errorf("at least two settings are needed")
	}
	sums := make([][]float64, len(errors)) // by setting, then by block
	for i, e := range errors {
		if len(e) != len(errors[0]) || len(e) < blocks {
			return 0, fmt.Errorf("setting %d has %d periods; all need the same number, at least %d", i, len(e), blocks)
		}
		for _, v := range e {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, fmt.Errorf("setting %d has an error of %v", i, v)
			}
		}
		sums[i] = blockSums(e, blocks)
	}
	overfit, splits := 0, 0
	for chosen := range 1 << blocks {
		if bitCount(chosen) != blocks/2 {
			continue
		}
		splits++
		if choosesPoorly(sums, chosen) {
			overfit++
		}
	}
	return float64(overfit) / float64(splits), nil
}

// blockSums drops the few oldest periods that do not fill a block, so that every block
// has the same length and sums can be compared.
func blockSums(x []float64, blocks int) []float64 {
	size := len(x) / blocks
	x = x[len(x)-size*blocks:]
	out := make([]float64, blocks)
	for b := range out {
		for _, v := range x[b*size : (b+1)*size] {
			out[b] += v
		}
	}
	return out
}

func bitCount(n int) int {
	count := 0
	for ; n > 0; n &= n - 1 {
		count++
	}
	return count
}

// choosesPoorly reports whether the setting with the least error in the chosen blocks has
// an above-median error in the others.
func choosesPoorly(sums [][]float64, chosen int) bool {
	inside, outside := make([]float64, len(sums)), make([]float64, len(sums))
	for i, blocks := range sums {
		for b, sum := range blocks {
			if chosen&(1<<b) != 0 {
				inside[i] += sum
				continue
			}
			outside[i] += sum
		}
	}
	best := slices.Index(inside, slices.Min(inside))
	return outside[best] > Quantile(outside, 0.5)
}
