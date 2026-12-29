package premium_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/premium"
)

// The figures of docs/PREREGISTRATION.md, copied from there.
func TestTableIsAsRegistered(t *testing.T) {
	registered := []struct {
		sort, model, factor string
		winner              int // the decile claimed to do best
		cost                float64
	}{
		{"value", "value", "hml", 10, 0.006},
		{"profitability", "profitability", "rmw", 10, 0.004},
		{"investment", "investment", "cma", 1, 0.012},
		{"momentum", "momentum", "wml", 10, 0.03},
		{"variance", "low-volatility", "", 1, 0.006},
		{"beta", "low-beta", "", 1, 0.006},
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
	}
}

func TestScoresAreEvenlySpaced(t *testing.T) {
	for d := 2; d <= premium.Deciles; d++ {
		if step := premium.Value.Score(d) - premium.Value.Score(d-1); math.Abs(step-2.0/9) > 1e-12 {
			t.Errorf("the step to decile %d is %v", d, step)
		}
	}
}
