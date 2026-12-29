package evidence_test

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/study"
)

// noise answers at random.
type noise struct{ rng *rand.Rand }

func (n noise) SumAhead(_ context.Context, pasts [][]float64, steps int) ([]float64, error) {
	out := make([]float64, len(pasts))
	for i := range out {
		out[i] = float64(steps) * math.Exp(0.5*n.rng.NormFloat64())
	}
	return out, nil
}

// blendWorld is a world in which Chronos-3 was asked. With truth, it knows the next month.
func blendWorld(t *testing.T, truth float64) fake {
	t.Helper()
	data := world(t, 0.9)
	rng := rand.New(rand.NewPCG(9, 9))
	for _, h := range domain.Horizons() {
		answers, err := study.AskPretrained(context.Background(), data, noise{rng}, h)
		if err != nil {
			t.Fatal(err)
		}
		for i, asset := range series.DailyAssets() {
			variance := data[series.DailyVariance(asset)]
			_, last := variance.Span()
			all, now := answers[i].Observations, 0
			data.add(t, answers[i].Name, all[0].Month(), all[len(all)-1].Month(), func() float64 {
				o := all[now]
				now++
				next, ok := variance.AsOf(last.End()).At(o.Month().Add(1))
				if !ok || truth == 0 {
					return o.Value()
				}
				return truth*math.Log(next/1e-4)/2 + o.Value()
			})
		}
	}
	return data
}

func TestTheBlendIsUsedOnlyIfItHelps(t *testing.T) {
	if testing.Short() {
		t.Skip("takes long; CI runs it in a job of its own")
	}
	for name, truth := range map[string]float64{"knows more": 1, "says nothing": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, data := context.Background(), blendWorld(t, truth)
			developed, err := evidence.DevelopBlend(ctx, data)
			if err != nil {
				t.Fatal(err)
			}
			found, err := evidence.ConfirmBlend(ctx, data, developed)
			if err != nil {
				t.Fatal(err)
			}
			for _, b := range found {
				if b.Used() != (truth > 0) || (b.Holdout != nil) != (truth > 0) {
					t.Errorf("%d months: used %v, development %+v, holdout %+v, unseen %+v", b.Months, b.Used(), b.Development, b.Holdout, b.Unseen)
				}
			}
			if _, err := evidence.ConfirmBlend(ctx, data, found); truth > 0 && err == nil {
				t.Error("the holdout could be run twice")
			}
		})
	}
}
