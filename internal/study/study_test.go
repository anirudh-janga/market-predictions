package study_test

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/stats"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

const months = 400

var start = domain.MonthOf(1950, time.January)

// fake holds series made by a function of the month's index.
type fake map[string]timeline.Series

func (f fake) Series(_ context.Context, name string) (timeline.Series, error) {
	s, ok := f[name]
	if !ok {
		return timeline.Series{}, fmt.Errorf("no series %s", name)
	}
	return s, nil
}

func (f fake) add(t *testing.T, name string, lag int, value func(i int) float64) {
	t.Helper()
	var obs []timeline.Observation
	for i := range months {
		m := start.Add(i)
		o, err := timeline.Observe(m, value(i), m.Add(lag).End())
		if err != nil {
			t.Fatal(err)
		}
		obs = append(obs, o)
	}
	s, err := timeline.NewSeries(name, obs)
	if err != nil {
		t.Fatal(err)
	}
	f[name] = s
}

// world builds random data that is replaced by other random data for every figure
// published after month changed.
func world(t *testing.T, changed int) fake {
	t.Helper()
	before, after := rand.New(rand.NewPCG(1, 1)), rand.New(rand.NewPCG(2, 2))
	f := fake{}
	draw := func(lag int, centre, spread float64) func(int) float64 {
		return func(i int) float64 {
			x, y := before.Float64(), after.Float64()
			if i+lag > changed {
				x = y
			}
			return centre + spread*(x-0.5)
		}
	}
	f.add(t, shiller.Price, 0, draw(0, 100, 20))
	f.add(t, shiller.CPI, 1, draw(1, 10, 1))
	f.add(t, shiller.Dividend, 6, draw(6, 4, 1))
	f.add(t, shiller.Earnings, 6, draw(6, 8, 2))
	for _, factor := range []string{"mkt-rf", "rf", "hml", "rmw", "cma", "wml"} {
		f.add(t, french.FactorSeries("us", factor), 0, draw(0, 0.005, 0.05))
	}
	for d := 1; d <= 10; d++ {
		f.add(t, french.DecileSeries("value", d), 0, draw(0, 0.01, 0.1))
	}
	return f
}

func studies(t *testing.T, src study.Source) map[string]study.Study {
	t.Helper()
	ctx, out := context.Background(), map[string]study.Study{}
	add := func(name string, s study.Study, err error) {
		if err != nil {
			t.Fatal(err)
		}
		out[name] = s
	}
	market, err := study.Market(ctx, src, domain.OneYear)
	add("market", market, err)
	cross, err := study.CrossSection(ctx, src, "value", domain.OneYear)
	add("cross-section", cross, err)
	crowding, err := study.Crowding(ctx, src, domain.OneYear)
	add("crowding", crowding, err)
	risk, err := study.Risk(ctx, src, domain.OneYear)
	add("risk", risk, err)
	average := func(_ context.Context, returns []float64, months []int) ([]float64, bool, error) {
		return slices.Repeat([]float64{stats.StdDev(returns)}, len(months)), true, nil
	}
	volatility, err := study.ForecastVolatility(ctx, src, start.Add(months), average)
	if err != nil {
		t.Fatal(err)
	}
	with, err := study.RiskWith(ctx, src, domain.OneYear, volatility)
	add("risk with volatility", with, err)
	return out
}

// Whatever is published after a month must not change what the study knew in that month,
// nor any example that was settled by then.
func TestLaterDataNeverChangesEarlierKnowledge(t *testing.T) {
	const changed = 300
	now := start.Add(changed)
	original, altered := studies(t, world(t, months)), studies(t, world(t, changed))
	for name, s := range original {
		a, b := caseText(t, s, now), caseText(t, altered[name], now)
		if a != b {
			t.Errorf("%s: features changed\n%s\n%s", name, a, b)
		}
		if caseText(t, s, now.Add(12)) == caseText(t, altered[name], now.Add(12)) && name != "cross-section" {
			t.Errorf("%s: later features did not change, so this test proves nothing", name)
		}
		if x, y := settled(t, s, now), settled(t, altered[name], now); x != y {
			t.Errorf("%s: outcomes settled by then changed from %v to %v", name, x, y)
		}
		if x, y := settled(t, s, now.Add(24)), settled(t, altered[name], now.Add(24)); x == y {
			t.Errorf("%s: later outcomes did not change, so this test proves nothing", name)
		}
	}
}

func caseText(t *testing.T, s study.Study, m domain.Month) string {
	t.Helper()
	cases, ok, err := s.CasesAt(m)
	if err != nil || !ok {
		t.Fatalf("no cases at %s: %v", m, err)
	}
	return fmt.Sprint(cases)
}

// settled summarises the outcomes known by month m as the forecast of their mean.
func settled(t *testing.T, s study.Study, m domain.Month) float64 {
	t.Helper()
	h, err := s.History()
	if err != nil {
		t.Fatal(err)
	}
	p, err := model.Mean{}.Fit(h.KnownBy(m))
	if err != nil {
		t.Fatal(err)
	}
	cases, _, err := s.CasesAt(m)
	if err != nil {
		t.Fatal(err)
	}
	x, err := p.Predict(cases[0])
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if !(math.Abs(got-want) <= 1e-9) {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestMarketFiguresByHand(t *testing.T) {
	f := fake{}
	f.add(t, shiller.Price, 0, func(i int) float64 { return 100 * math.Exp(0.01*float64(i)) })
	f.add(t, shiller.CPI, 1, func(i int) float64 { return 10 * math.Exp(0.002*float64(i)) })
	f.add(t, shiller.Dividend, 6, func(int) float64 { return 1e-9 })
	f.add(t, shiller.Earnings, 6, func(i int) float64 { return 5 * math.Exp(0.002*float64(i)) })
	s, err := study.Market(context.Background(), f, domain.OneYear)
	if err != nil {
		t.Fatal(err)
	}
	// Real earnings are always 0.5, so CAPE is the price over CPI, one month late, over 0.5.
	cases, ok, err := s.CasesAt(start.Add(200))
	if err != nil || !ok {
		t.Fatalf("no case: %v", err)
	}
	x, err := cases[0].Feature(study.LogCAPE)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "log CAPE", x, math.Log(100*math.Exp(2)/(10*math.Exp(0.398))/0.5))
	// The real return is 12 × (1% − 0.2%) a year.
	near(t, "real return", settled(t, s, start.Add(300)), 0.096)
}

func TestCrossSectionMeasuresExcessOverTheMarket(t *testing.T) {
	f := fake{}
	f.add(t, french.FactorSeries("us", "mkt-rf"), 0, func(int) float64 { return 0.004 })
	f.add(t, french.FactorSeries("us", "rf"), 0, func(int) float64 { return 0.001 })
	for d := 1; d <= 10; d++ {
		f.add(t, french.DecileSeries("value", d), 0, func(int) float64 { return 0.01 })
	}
	s, err := study.CrossSection(context.Background(), f, "value", domain.ThreeYears)
	if err != nil {
		t.Fatal(err)
	}
	near(t, "excess return", settled(t, s, start.Add(300)), 12*(math.Log(1.01)-math.Log(1.005)))
}

func TestDecileScorePointsAtTheExpectedWinner(t *testing.T) {
	near(t, "high value", study.DecileScore("value", 10), 1)
	near(t, "low value", study.DecileScore("value", 1), -1)
	near(t, "low investment", study.DecileScore("investment", 1), 1)
}

// Returns that alternate between +a and -b have a known spread, and one that differs from
// the spread of their logs.
func TestRiskIsTheSpreadOfSimpleReturns(t *testing.T) {
	f := fake{}
	f.add(t, french.FactorSeries("us", "mkt-rf"), 0, func(i int) float64 { return 0.35*float64(i%2) - 0.3 + 0.001*math.Sin(float64(i)) })
	f.add(t, french.FactorSeries("us", "rf"), 0, func(int) float64 { return 0 })
	s, err := study.Risk(context.Background(), f, domain.OneYear)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := settled(t, s, start.Add(300)), math.Log(0.175*math.Sqrt(12.0/11)); math.Abs(got-want) > 0.01 {
		t.Errorf("log risk = %v, want about %v", got, want)
	}
}
