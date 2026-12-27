package premium_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/premium"
)

// The figures of docs/PREREGISTRATION.md, copied from there.
func TestTableIsAsRegistered(t *testing.T) {
	registered := []struct {
		sort, model, factor string
		winner              int // the decile claimed to do best
		cost                float64
		kept                [3]float64
	}{
		{"value", "value", "hml", 10, 0.006, [3]float64{1, 0.77, 0.61}},
		{"profitability", "profitability", "rmw", 10, 0.004, [3]float64{1, 0.77, 0.61}},
		{"investment", "investment", "cma", 1, 0.012, [3]float64{1, 0.77, 0.61}},
		{"momentum", "momentum", "wml", 10, 0.03, [3]float64{1.0 / 2, 1.0 / 6, 1.0 / 10}},
		{"variance", "low-volatility", "", 1, 0.006, [3]float64{}},
		{"beta", "low-beta", "", 1, 0.006, [3]float64{}},
	}
	all := premium.All()
	if len(all) != len(registered) {
		t.Fatalf("got %d premiums, want %d", len(all), len(registered))
	}
	for i, want := range registered {
		p := all[i]
		factor, replicated := p.Factor()
		if p.String() != want.sort || p.Model() != want.model || factor != want.factor || replicated != (want.factor != "") {
			t.Errorf("got %s, %s, %q; want %s, %s, %q", p, p.Model(), factor, want.sort, want.model, want.factor)
		}
		if p.Cost() != want.cost || p.Score(want.winner) != 1 || p.Score(11-want.winner) != -1 {
			t.Errorf("%s: cost %v, scores %v and %v", p, p.Cost(), p.Score(want.winner), p.Score(11-want.winner))
		}
		for j, h := range domain.Horizons() {
			if p.Kept(h) != want.kept[j] {
				t.Errorf("%s keeps %v over %s, want %v", p, p.Kept(h), h, want.kept[j])
			}
		}
	}
}

func TestScoresAreEvenlySpaced(t *testing.T) {
	for d := 2; d <= premium.Deciles; d++ {
		if step := premium.Value.Score(d) - premium.Value.Score(d-1); math.Abs(step-2.0/9) > 1e-12 {
			t.Errorf("the step to decile %d is %v", d, step)
		}
	}
}
