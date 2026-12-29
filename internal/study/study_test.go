package study_test

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/model"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

const months = 400

var start = domain.MonthOf(1950, time.January)

// fake holds series made by a function of the month's index.
type fake map[timeline.Name]timeline.Series

func (f fake) Series(_ context.Context, name timeline.Name) (timeline.Series, error) {
	s, ok := f[name]
	if !ok {
		return timeline.Series{}, fmt.Errorf("no series %s", name)
	}
	return s, nil
}

func (f fake) add(t *testing.T, name timeline.Name, value func(i int) float64) {
	t.Helper()
	var obs []timeline.Observation
	for i := range months {
		m := start.Add(i)
		o, err := timeline.Observe(m, value(i), m.End())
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
	draw := func(centre, spread float64) func(int) float64 {
		return func(i int) float64 {
			x, y := before.Float64(), after.Float64()
			if i > changed {
				x = y
			}
			return centre + spread*(x-0.5)
		}
	}
	f.add(t, series.MarketExcess, draw(0.005, 0.05))
	f.add(t, series.Bills, draw(0.005, 0.05))
	for _, asset := range series.DailyAssets() {
		f.add(t, series.DailyVariance(asset), draw(1e-4, 1e-4))
	}
	return f
}

func movement(t *testing.T, src study.Source) study.Study {
	t.Helper()
	s, err := study.Movement(context.Background(), src, domain.OneQuarter)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Whatever is published after a month must not change what the study knew in that month,
// nor any example that was settled by then.
func TestLaterDataNeverChangesEarlierKnowledge(t *testing.T) {
	const changed = 300
	now := start.Add(changed)
	original, altered := movement(t, world(t, months)), movement(t, world(t, changed))
	if a, b := caseText(t, original, now), caseText(t, altered, now); a != b {
		t.Errorf("features changed\n%s\n%s", a, b)
	}
	if x, y := settled(t, original, now), settled(t, altered, now); x != y {
		t.Errorf("outcomes settled by then changed from %v to %v", x, y)
	}
	later, much := now.Add(12), now.Add(24)
	if caseText(t, original, later) == caseText(t, altered, later) || settled(t, original, much) == settled(t, altered, much) {
		t.Error("later features or outcomes did not change, so this test proves nothing")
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
	p, err := model.NewRegression("mean").Fit(h.KnownBy(m))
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

func TestPastMarketByHand(t *testing.T) {
	f := fake{}
	f.add(t, series.MarketExcess, func(i int) float64 { return 0.0001 * float64(i%2) })
	f.add(t, series.Bills, func(int) float64 { return 0.01 })
	past, err := study.PastMarket(context.Background(), f, domain.OneMonth, start.Add(300))
	if err != nil || len(past) != 301 {
		t.Fatalf("%d past months, %v; want 301", len(past), err)
	}
	near(t, "first past month", past[0], 12*math.Log(1.01))
	near(t, "second past month", past[1], 12*math.Log(1.0101))
}
