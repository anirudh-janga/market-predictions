package study

import (
	"context"
	"fmt"
	"math"

	"github.com/anirudh-janga/market-predictions/internal/chaos"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/game"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Features of the studies on Ken French data.
const (
	Score           model.Feature = "score"             // from -1 to +1, the end expected to win
	ShareGain       model.Feature = "share-gain"        // replicator share above an equal share
	LogVolatility36 model.Feature = "log-volatility-36" // of monthly market returns
	Entropy         model.Feature = "permutation-entropy"
	Hurst           model.Feature = "dfa-exponent"

	ExpectedVolatility model.Feature = "expected-log-volatility" // from a model of changing volatility
)

const numDeciles = 10

// DecileScore places a decile evenly between -1 and +1. Sorts expected to reward low
// values are turned round, so that +1 is always the end expected to win.
func DecileScore(sort string, decile int) float64 {
	z := 2*float64(decile-1)/(numDeciles-1) - 1
	if RewardsLow(sort) {
		return -z
	}
	return z
}

// RewardsLow reports whether the registered claim is that low values of a sort win.
func RewardsLow(sort string) bool {
	return sort == "investment" || sort == "variance" || sort == "beta"
}

// MarketSeries names the series that MarketReturns reads.
func MarketSeries() []string {
	return []string{french.FactorSeries("us", "mkt-rf"), french.FactorSeries("us", "rf")}
}

// MarketReturns returns the simple monthly returns of the US market, bills included.
func MarketReturns(r timeline.Reader, last domain.Month, months int) ([]float64, bool) {
	names := MarketSeries()
	excess, okExcess := r.Window(names[0], last, months)
	bills, okBills := r.Window(names[1], last, months)
	if !okExcess || !okBills {
		return nil, false
	}
	for i := range excess {
		excess[i] += bills[i]
	}
	return excess, true
}

// CrossSection asks how much each decile of a sort returns beyond the US market.
func CrossSection(ctx context.Context, src Source, sort string, h domain.Horizon) (Study, error) {
	names := MarketSeries()
	for d := 1; d <= numDeciles; d++ {
		names = append(names, french.DecileSeries(sort, d))
	}
	lib, first, last, err := load(ctx, src, names...)
	if err != nil {
		return Study{}, fmt.Errorf("%s study: %w", sort, err)
	}
	cases := make([]model.Case, numDeciles)
	for i := range cases {
		c, err := model.NewCase(names[2+i], map[model.Feature]float64{Score: DecileScore(sort, i+1)})
		if err != nil {
			return Study{}, fmt.Errorf("%s study: %w", sort, err)
		}
		cases[i] = c
	}
	return Study{
		first: first, last: last, horizon: h, library: lib,
		cases: func(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
			_, ok := r.At(names[2], t)
			return cases, ok, nil
		},
		outcomes: func(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
			return excessGrowth(r, names[2:], from, months)
		},
	}, nil
}

// excessGrowth returns each portfolio's average annual log return beyond the market's.
func excessGrowth(r timeline.Reader, portfolios []string, from domain.Month, months int) ([]float64, bool) {
	market, ok := MarketReturns(r, from.Add(months), months)
	if !ok {
		return nil, false
	}
	out, benchmark := make([]float64, len(portfolios)), logGrowth(market)
	for i, name := range portfolios {
		returns, ok := r.Window(name, from.Add(months), months)
		if !ok {
			return nil, false
		}
		out[i] = (logGrowth(returns) - benchmark) * 12 / float64(months)
	}
	return out, true
}

// Crowding asks whether US factors earn less after capital has flowed into them, with flows
// inferred from past returns by the replicator equation.
func Crowding(ctx context.Context, src Source, h domain.Horizon) (Study, error) {
	var names []string
	for _, f := range []string{"hml", "rmw", "cma", "wml"} {
		names = append(names, french.FactorSeries("us", f))
	}
	lib, first, last, err := load(ctx, src, names...)
	if err != nil {
		return Study{}, fmt.Errorf("crowding study: %w", err)
	}
	return Study{
		first: first, last: last, horizon: h, library: lib,
		cases: func(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
			return crowdingCases(r, names, t)
		},
		outcomes: func(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
			growth, ok := totalGrowth(r, names, from.Add(months), months)
			for i := range growth {
				growth[i] *= 12 / float64(months)
			}
			return growth, ok
		},
	}, nil
}

func crowdingCases(r timeline.Reader, names []string, t domain.Month) ([]model.Case, bool, error) {
	growth, ok := totalGrowth(r, names, t, 60)
	if !ok {
		return nil, false, nil
	}
	cases := make([]model.Case, len(names))
	for i, share := range game.ReplicatorShares(growth) {
		gain := share - 1/float64(len(names))
		c, err := model.NewCase(names[i], map[model.Feature]float64{ShareGain: gain})
		if err != nil {
			return nil, false, err
		}
		cases[i] = c
	}
	return cases, true, nil
}

func totalGrowth(r timeline.Reader, names []string, last domain.Month, months int) ([]float64, bool) {
	out := make([]float64, len(names))
	for i, name := range names {
		returns, ok := r.Window(name, last, months)
		if !ok {
			return nil, false
		}
		out[i] = logGrowth(returns)
	}
	return out, true
}

// Risk asks how volatile the US market will be, on a log scale.
func Risk(ctx context.Context, src Source, h domain.Horizon) (Study, error) {
	lib, first, last, err := load(ctx, src, MarketSeries()...)
	if err != nil {
		return Study{}, fmt.Errorf("risk study: %w", err)
	}
	return Study{
		first: first, last: last, horizon: h, library: lib,
		cases: riskCases,
		outcomes: func(r timeline.Reader, from domain.Month, months int) ([]float64, bool) {
			returns, ok := MarketReturns(r, from.Add(months), months)
			return []float64{math.Log(stats.StdDev(returns))}, ok
		},
	}, nil
}

// riskMemory is how many months of returns a forecast of risk needs.
const riskMemory = 120

func riskCases(r timeline.Reader, t domain.Month) ([]model.Case, bool, error) {
	returns, ok := MarketReturns(r, t, riskMemory)
	if !ok {
		return nil, false, nil
	}
	entropy, err := chaos.PermutationEntropy(returns, 4)
	if err != nil {
		return nil, false, err
	}
	sizes := make([]float64, riskMemory)
	for i, x := range returns {
		sizes[i] = math.Abs(x)
	}
	hurst, err := chaos.DFAExponent(sizes, []int{8, 10, 12, 15, 20, 24, 30})
	if err != nil {
		return nil, false, err
	}
	c, err := model.NewCase("us-market", map[model.Feature]float64{
		LogVolatility36: math.Log(stats.StdDev(returns[riskMemory-36:])),
		Entropy:         entropy,
		Hurst:           hurst,
	})
	return []model.Case{c}, true, err
}
