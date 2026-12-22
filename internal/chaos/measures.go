package chaos

import (
	"fmt"
	"maps"
	"math"
	"slices"
)

// PermutationEntropy measures how evenly the possible orderings of successive values occur
// (Bandt and Pompe, 2002). It is 1 for pure noise and 0 for a series that always rises.
func PermutationEntropy(x []float64, order int) (float64, error) {
	if order < 2 || order > 7 {
		return 0, fmt.Errorf("order must be from 2 to 7, not %d", order)
	}
	patterns := len(x) - order + 1
	if patterns < 2 {
		return 0, fmt.Errorf("%d values are too few for order %d", len(x), order)
	}
	if err := checkFinite(x); err != nil {
		return 0, err
	}
	counts := map[int]int{}
	for i := range patterns {
		counts[ordinalPattern(x[i:i+order])]++
	}
	entropy, possible := 0.0, 1.0
	for n := 2; n <= order; n++ {
		possible *= float64(n)
	}
	// Map order is random, and so would be the rounding of the sum.
	for _, c := range slices.Sorted(maps.Values(counts)) {
		p := float64(c) / float64(patterns)
		entropy -= p * math.Log(p)
	}
	return entropy / math.Log(possible), nil
}

// ordinalPattern numbers the ordering of the values: digit i is the count of later values
// smaller than value i.
func ordinalPattern(x []float64) int {
	code := 0
	for i := range x {
		smaller := 0
		for _, later := range x[i+1:] {
			if later < x[i] {
				smaller++
			}
		}
		code = code*len(x) + smaller
	}
	return code
}

// DFAExponent estimates long memory by detrended fluctuation analysis with straight-line
// trends (Peng and others, 1994). It is about 0.5 without memory, above when moves tend to
// persist, and below when they tend to reverse.
func DFAExponent(x []float64, boxes []int) (float64, error) {
	if len(boxes) < 2 {
		return 0, fmt.Errorf("at least two box sizes are needed")
	}
	if slices.Min(boxes) < 4 || slices.Max(boxes) > len(x)/2 {
		return 0, fmt.Errorf("box sizes must be from 4 to half of the %d values", len(x))
	}
	if err := checkFinite(x); err != nil {
		return 0, err
	}
	// A computed variance would be slightly above zero for a constant, because of rounding.
	if slices.Min(x) == slices.Max(x) {
		return 0, fmt.Errorf("the values do not vary")
	}
	if slices.Min(boxes) == slices.Max(boxes) {
		return 0, fmt.Errorf("box sizes must differ")
	}
	profile, sum, centre := make([]float64, len(x)), 0.0, mean(x)
	for i, v := range x {
		sum += v - centre
		profile[i] = sum
	}
	logSize, logFluctuation := make([]float64, len(boxes)), make([]float64, len(boxes))
	for i, size := range boxes {
		f := fluctuation(profile, size)
		if !(f > 0) {
			return 0, fmt.Errorf("no fluctuation in boxes of %d", size)
		}
		logSize[i], logFluctuation[i] = math.Log(float64(size)), math.Log(f)
	}
	return slope(logSize, logFluctuation), nil
}

// fluctuation returns the root mean squared distance of the profile from a straight line
// fitted in each box.
func fluctuation(profile []float64, size int) float64 {
	index := make([]float64, size)
	for i := range index {
		index[i] = float64(i)
	}
	total, boxes := 0.0, len(profile)/size
	for b := range boxes {
		box := profile[b*size : (b+1)*size]
		k := slope(index, box)
		mx, my := mean(index), mean(box)
		for i, y := range box {
			miss := y - my - k*(index[i]-mx)
			total += miss * miss
		}
	}
	return math.Sqrt(total / float64(boxes*size))
}

func mean(x []float64) float64 {
	sum := 0.0
	for _, v := range x {
		sum += v
	}
	return sum / float64(len(x))
}

// slope returns the least-squares slope of y on x. Callers ensure that x varies.
func slope(x, y []float64) float64 {
	mx, my, sxx, sxy := mean(x), mean(y), 0.0, 0.0
	for i := range x {
		sxx += (x[i] - mx) * (x[i] - mx)
		sxy += (x[i] - mx) * (y[i] - my)
	}
	return sxy / sxx
}
