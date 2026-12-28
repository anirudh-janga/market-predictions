package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// calculator returns fixed answers and keeps the returns it was last given.
type calculator struct {
	calls int
	seen  []float64
	err   error
}

func worker() *calculator { return &calculator{} }

func (*calculator) State() compute.State { return compute.Ready }

func (c *calculator) saw(x []float64) error {
	c.calls++
	c.seen = x
	return c.err
}

func (c *calculator) MeanAboveZero(_ context.Context, in compute.MeanInput) (compute.MeanTest, error) {
	return compute.MeanTest{Mean: 0.01, StandardError: 0.002, PValue: 0.04}, c.saw(in.Values)
}

func (c *calculator) PermutationEntropy(_ context.Context, in compute.EntropyInput) (compute.Entropy, error) {
	return compute.Entropy{Entropy: 0.98}, c.saw(in.Values)
}

func (c *calculator) LongMemory(context.Context, compute.MemoryInput) (compute.Memory, error) {
	return compute.Memory{Exponent: 0.6}, c.err
}

func (c *calculator) Nonlinearity(context.Context, compute.NonlinearityInput) (compute.Nonlinearity, error) {
	return compute.Nonlinearity{PValue: 0.2}, c.err
}

func (c *calculator) Volatility(_ context.Context, in compute.VolatilityInput) (compute.Volatility, error) {
	return compute.Volatility{Expected: []float64{0.04, 0.05, 0.06}, Fitted: true, Persistence: 0.9}, c.saw(in.Returns)
}

func (c *calculator) Simulation(_ context.Context, in compute.SimulationInput) (compute.Simulation, error) {
	return compute.Simulation{Bands: []compute.Band{{Months: 60, Low: 0.5, Lower: 0.9, Middle: 1.4, Upper: 2, High: 3}}, Loss: 0.3}, c.saw(in.Returns)
}

// calculating returns a service that follows EXM, with its prices and the market's
// returns.
func calculating(t *testing.T) (*app.Service, *calculator, *clock) {
	t.Helper()
	ctx, clock, fake := context.Background(), newClock(), worker()
	published, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	s := app.NewService(openWithResearch(t), registry{}, exchange{}, app.Worker{Calculator: fake, Version: "1"}, nil, published,
		func() time.Time { return clock.now })
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, nil); err != nil {
		t.Fatal(err)
	}
	return s, fake, clock
}

func TestEveryKindRunsAndIsKept(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, fake, clock := calculating(t)
	for _, k := range s.Kinds() {
		for _, subject := range []string{"exm", app.USMarket} {
			got, err := s.Calculate(ctx, k.Name, subject)
			if err != nil {
				t.Fatal(err)
			}
			if got.Notice == "" || got.Evidence == "" || len(got.Lines) == 0 || len(got.Figures) == 0 || got.Months != len(fake.seen) || got.To != "2026-06" {
				t.Errorf("%s for %s is incomplete: %+v", k.Name, subject, got)
			}
			calls := fake.calls
			clock.now = clock.now.Add(time.Hour)
			again, err := s.Calculate(ctx, k.Name, subject)
			if err != nil || fake.calls != calls || text(t, again) != text(t, got) {
				t.Errorf("%s for %s was calculated twice, or changed: %v", k.Name, subject, err)
			}
		}
	}
	kept, err := s.Calculations(ctx, "EXM")
	if err != nil || len(kept) != len(s.Kinds()) {
		t.Errorf("%d results kept for EXM, %v; want one of each kind", len(kept), err)
	}
}

func text(t *testing.T, c app.Calculation) string {
	t.Helper()
	out, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestNewDataIsCalculatedAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, fake, _ := calculating(t)
	if _, err := s.Calculate(ctx, "returns", "EXM"); err != nil {
		t.Fatal(err)
	}
	before := fake.seen[len(fake.seen)-1]
	csv := "date,close\n2026-04-30,100\n2026-05-31,100\n2026-06-30,110\n"
	if _, err := s.ImportPrices(ctx, "EXM", strings.NewReader(csv)); err != nil {
		t.Fatal(err)
	}
	got, err := s.Calculate(ctx, "returns", "EXM")
	if err != nil {
		t.Fatal(err)
	}
	if last := fake.seen[len(fake.seen)-1]; last == before || math.Abs(last-math.Log(1.1)) > 1e-9 || got.To != "2026-06" {
		t.Errorf("the last return is %v, up to %s; want that of the new prices", last, got.To)
	}
}

func TestAPartlyCoveredMonthIsLeftOut(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, _, clock := calculating(t)
	if _, err := s.ImportPrices(ctx, "EXM", strings.NewReader("date,close\n2026-07-10,100\n")); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.AddDate(0, 2, 0)
	if got, err := s.Calculate(ctx, "returns", "EXM"); err != nil || got.To != "2026-06" {
		t.Errorf("used months up to %s, %v; July ended without prices after the 10th", got.To, err)
	}
}

func TestGradesAreShown(t *testing.T) {
	t.Parallel()
	s, _, _ := calculating(t)
	got, err := s.Calculate(context.Background(), "volatility", app.USMarket)
	if err != nil || !strings.HasSuffix(got.Evidence, "not supported") {
		t.Errorf("evidence is %q, %v; the model failed its test", got.Evidence, err)
	}
}

func TestCalculationsThatCannotRun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s, fake, _ := calculating(t)
	for _, test := range [][3]string{
		{"magic", "EXM", "choose from returns"}, {"returns", "OTHER", "follow it first"}, {"returns", "?", "ticker"},
	} {
		if _, err := s.Calculate(ctx, test[0], test[1]); err == nil || !strings.Contains(err.Error(), test[2]) {
			t.Errorf("%s for %s gave %v; want %q", test[0], test[1], err, test[2])
		}
	}
	fake.err = errors.New("no Python")
	if _, err := s.Calculate(ctx, "chaos", "EXM"); !errors.Is(err, fake.err) {
		t.Errorf("got %v, want the calculator's error", err)
	}
	if kept, err := s.Calculations(ctx, "EXM"); err != nil || len(kept) != 0 {
		t.Errorf("a failure was kept: %v, %v", kept, err)
	}
}
