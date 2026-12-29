package backtest_test

import (
	"context"
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/backtest"
	"github.com/anirudh-janga/market-predictions/internal/model"
)

func mix() backtest.Mix {
	return backtest.Mix{Shares: []float64{0.1, 0.2, 0.3, 0.4}, Start: 0.2, MinMonths: 120}
}

func signalTrack(t *testing.T, effect float64) backtest.Track {
	t.Helper()
	track, err := backtest.Walk(context.Background(), simulate(t, 700, effect, 3),
		model.NewRegression("signal", signal), model.NewRegression("mean"), 120, never)
	if err != nil {
		t.Fatal(err)
	}
	return track
}

func TestTheShareFollowsPastErrors(t *testing.T) {
	for name, c := range map[string]struct{ effect, want float64 }{
		"a good model gets the most": {1, 0.4}, "a useless one the least": {0, 0.1},
	} {
		track := signalTrack(t, c.effect)
		first := track.Scores()[0].Origin()
		if got := track.ShareIn(first.Add(130), mix()); got != 0.2 { // 119 outcomes are known
			t.Errorf("%s: a share of %v before 120 outcomes are known, want 0.2", name, got)
		}
		if got := track.ShareIn(never, mix()); got != c.want {
			t.Errorf("%s: a share of %v, want %v", name, got, c.want)
		}
	}
}

func TestMixedLiesBetweenModelAndBaseline(t *testing.T) {
	track := signalTrack(t, 1)
	mixed, err := track.Mixed("both", mix())
	if err != nil {
		t.Fatal(err)
	}
	before := track.Scores()
	for i, s := range mixed.Scores() {
		own := before[i].Forecast().Mean()
		share := track.ShareIn(s.Origin(), mix())
		if want := s.Baseline() + share*(own-s.Baseline()); math.Abs(s.Forecast().Mean()-want) > 1e-12 {
			t.Fatalf("%s: %v, want %v", s.Origin(), s.Forecast().Mean(), want)
		}
	}
	if mixed.RSquared() <= 0 || mixed.RSquared() >= track.RSquared() {
		t.Errorf("R² of %v, want one between 0 and %v", mixed.RSquared(), track.RSquared())
	}
}
