package app_test

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// dailyExchange has a price for each weekday.
type dailyExchange struct{ exchange }

func (dailyExchange) Fetch(_ context.Context, _ domain.Ticker, first, last domain.Date) ([]domain.Quote, error) {
	rng := rand.New(rand.NewPCG(3, 3))
	var out []domain.Quote
	usd := 80.0
	for i := range last.DaysSince(first) + 1 {
		usd *= math.Exp(0.01 * rng.NormFloat64())
		p, err := domain.NewPrice(usd)
		if err != nil {
			return nil, err
		}
		if i%7 < 5 {
			out = append(out, domain.NewQuote(first.AddDays(i), p))
		}
	}
	return out, nil
}

// wild expects a variance nine times the average, or fails.
type wild struct{ err error }

func (w wild) SumAhead(_ context.Context, pasts [][]float64, steps int) ([]float64, error) {
	return slices.Repeat([]float64{9 * float64(steps)}, len(pasts)), w.err
}

func TestTheRangeBlendsTheMethodsThatAnswer(t *testing.T) {
	t.Parallel()
	found, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	blends, err := evidence.PublishedBlend()
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		expert  app.Expert
		method  string
		width   string
		weights []float64
	}{
		"both":               {app.Expert{Summer: wild{}, Tested: blends}, "blend", "three-windows 60%, chronos-3 40%", []float64{0.6, 0.4}},
		"no answer":          {app.Expert{Summer: wild{errors.New("not ready")}, Tested: blends}, "three-windows", "three-windows 100%", []float64{1}},
		"no expert":          {app.Expert{}, "three-windows", "three-windows 100%", []float64{1}},
		"expert that failed": {app.Expert{Summer: wild{}, Tested: failing(blends)}, "three-windows", "three-windows 100%", []float64{1, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db, now := openWithResearch(t), newClock()
			s := app.NewService(db, registry{}, dailyExchange{}, app.Worker{Calculator: worker(), Version: "1"}, c.expert, nil, found, func() time.Time { return now.now })
			if _, err := s.Follow(context.Background(), "EXM", "42"); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Refresh(context.Background()); err != nil {
				t.Fatal(err)
			}
			a := analyse(t, s)
			o := a.Outlooks[1]
			var weights []float64
			for _, m := range o.Methods {
				weights = append(weights, m.Weight)
			}
			if !strings.Contains(o.Width, c.width) || !slices.Equal(weights, c.weights) {
				t.Errorf("width from %q with weights %v, want %q and %v", o.Width, weights, c.width, c.weights)
			}
			if asked := strings.Contains(strings.Join(a.Unknown, "\n"), "Chronos-3"); asked != (name == "no answer") {
				t.Errorf("cannot say %q", a.Unknown)
			}
			kept, err := db.Forecasts(context.Background())
			if err != nil || len(kept) != 2 || kept[1].Method() != c.method || len(kept[1].Estimates()) != len(c.weights) {
				t.Errorf("kept %+v, %v", kept, err)
			}
		})
	}
}

// failing returns the results as if the blend had lost since 2007.
func failing(blends []evidence.Blend) []evidence.Blend {
	out := slices.Clone(blends)
	for i, b := range out {
		h := *b.Holdout
		h.RSquared = -0.1
		out[i].Holdout = &h
	}
	return out
}

// Chronos-3 expected three times the usual movement, which did not come, so it must lose weight.
func TestAMissCostsWeight(t *testing.T) {
	t.Parallel()
	found, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	blends, err := evidence.PublishedBlend()
	if err != nil {
		t.Fatal(err)
	}
	db, now := openWithResearch(t), newClock()
	s := app.NewService(db, registry{}, dailyExchange{}, app.Worker{Calculator: worker(), Version: "1"},
		app.Expert{Summer: wild{}, Tested: blends}, nil, found, func() time.Time { return now.now })
	if _, err := s.Follow(context.Background(), "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	weight := func() float64 {
		if _, err := s.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
		return analyse(t, s).Outlooks[0].Methods[1].Weight
	}
	first := weight()
	now.now = now.now.AddDate(0, 0, 40)
	if later := weight(); first != 0.4 || later >= first || later < 0.35 {
		t.Errorf("the weight went from %v to %v, want slowly down from 0.4", first, later)
	}
}
