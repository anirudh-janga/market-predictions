package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
)

func averageReturn(ctx context.Context, c Calculator, s sample) ([]Line, map[string]any, error) {
	const lags = 12
	got, err := c.MeanAboveZero(ctx, compute.MeanInput{Values: s.Returns, Lags: lags})
	if err != nil {
		return nil, nil, err
	}
	yearly := func(monthly float64) string { return percent(math.Expm1(12 * monthly)) }
	lines := []Line{
		{"Average", yearly(got.Mean) + " a year"},
		{"Likely range", fmt.Sprintf("%s to %s a year (95%%)", yearly(got.Mean-1.96*got.StandardError), yearly(got.Mean+1.96*got.StandardError))},
		{"Luck", fmt.Sprintf("p %s: the chance to do this well if the true average were zero", chance(got.PValue))},
	}
	return withFigures(lines, got)
}

func expectedVolatility(ctx context.Context, c Calculator, s sample) ([]Line, map[string]any, error) {
	in := compute.VolatilityInput{Returns: s.Returns}
	for _, h := range domain.Horizons() {
		in.Months = append(in.Months, h.Months())
	}
	got, err := c.Volatility(ctx, in)
	if err != nil {
		return nil, nil, err
	}
	var lines []Line
	for i, h := range domain.Horizons() {
		lines = append(lines, Line{years(h.Years()), percent(got.Expected[i]*math.Sqrt(12)) + " a year"})
	}
	if got.Fitted {
		lines = append(lines, Line{"Shocks", fmt.Sprintf("%.0f%% of a jump in volatility is left after a month", 100*got.Persistence)})
	} else {
		lines = append(lines, Line{"Model", "it did not fit, so this is the volatility of all past months"})
	}
	return withFigures(lines, got)
}

func chaosMeasures(ctx context.Context, c Calculator, s sample) ([]Line, map[string]any, error) {
	entropy, err := c.PermutationEntropy(ctx, compute.EntropyInput{Values: s.Returns, Order: 4})
	if err != nil {
		return nil, nil, err
	}
	sizes := make([]float64, len(s.Returns))
	for i, x := range s.Returns {
		sizes[i] = math.Abs(x)
	}
	memory, err := c.LongMemory(ctx, compute.MemoryInput{Values: sizes, Boxes: []int{8, 10, 12, 15, 20, 24, 30}})
	if err != nil {
		return nil, nil, err
	}
	// The settings of the published test, which first scaled the returns by past volatility.
	structure, err := c.Nonlinearity(ctx, compute.NonlinearityInput{
		Values: s.Returns, Dimension: 3, Exclude: 12, Neighbours: 10, Steps: 6, Surrogates: 199, Seed: 1,
	})
	if err != nil {
		return nil, nil, err
	}
	verdict := "none found beyond linear correlation"
	if structure.PValue < 0.05 {
		verdict = "found, which changing volatility can also cause"
	}
	lines := []Line{
		{"Order", fmt.Sprintf("entropy %.3f, where 1 is pure noise", entropy.Entropy)},
		{"Memory", fmt.Sprintf("exponent %.2f for the size of moves, where 0.5 is none", memory.Exponent)},
		{"Structure", fmt.Sprintf("%s (p %s)", verdict, chance(structure.PValue))},
	}
	return withFigures(lines, struct {
		compute.Entropy
		compute.Memory
		compute.Nonlinearity
	}{entropy, memory, structure})
}

func simulatedPaths(ctx context.Context, c Calculator, s sample) ([]Line, map[string]any, error) {
	const paths, seed = 10_000, 1
	got, err := c.Simulation(ctx, compute.SimulationInput{
		Returns: s.Returns, Growth: s.Growth, Months: domain.FiveYears.Months(), Paths: paths, Seed: seed,
	})
	if err != nil {
		return nil, nil, err
	}
	var lines []Line
	for _, b := range got.Bands {
		if b.Months == 12 || b.Months == 36 || b.Months == 60 {
			lines = append(lines, Line{years(b.Months / 12), fmt.Sprintf("$100 becomes $%.0f; half of paths $%.0f to $%.0f, nine in ten $%.0f to $%.0f",
				100*b.Middle, 100*b.Lower, 100*b.Upper, 100*b.Low, 100*b.High)})
		}
	}
	lines = append(lines,
		Line{"Loss", percent(got.Loss) + " of paths end below the start"},
		Line{"Deepest fall", percent(got.Fall) + " in the middle path"},
		Line{"Assumes", fmt.Sprintf("growth of the US market so far, %s a year, for every company", percent(math.Expm1(12*s.Growth)))},
	)
	return withFigures(lines, got)
}

func percent(x float64) string { return fmt.Sprintf("%.1f%%", 100*x) }

func chance(p float64) string {
	if p < 0.001 {
		return "< 0.001"
	}
	return fmt.Sprintf("= %.3f", p)
}

func years(n int) string {
	if n == 1 {
		return "1 year"
	}
	return fmt.Sprintf("%d years", n)
}

// withFigures adds every field of the result under the name it has in JSON.
func withFigures(lines []Line, result any) ([]Line, map[string]any, error) {
	text, err := json.Marshal(result)
	if err != nil {
		return nil, nil, err
	}
	var figures map[string]any
	err = json.Unmarshal(text, &figures)
	return lines, figures, err
}
