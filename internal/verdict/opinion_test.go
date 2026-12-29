package verdict_test

import (
	"math"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/verdict"
)

func TestOpinionsAreSettledByLean(t *testing.T) {
	r := verdict.NewOpinions()
	add := func(lean, made, today string, prices ...domain.Quote) {
		t.Helper()
		o := must[domain.Opinion](t)(domain.NewOpinion(
			must[domain.Ticker](t)(domain.NewTicker("EXM")), lean, "why", "agent", must[domain.Date](t)(domain.ParseDate(made))))
		r.Add(o, prices, must[domain.Date](t)(domain.ParseDate(today)))
	}
	first := quote(t, "2020-03-31", 100)
	add("bullish", "2020-03-31", "2020-07-01", first, quote(t, "2020-06-30", 110), quote(t, "2020-07-01", 1))
	add("bullish", "2020-03-31", "2020-07-01", first, quote(t, "2020-06-30", 70), quote(t, "2020-07-01", 1))
	add("bullish", "2020-03-31", "2020-06-29", first)
	add("bearish", "2020-03-31", "2020-12-31", first)
	want := []struct {
		lean                     string
		waiting, judged, noPrice int
		gained, growth           float64
	}{{"bullish", 1, 2, 0, 0.5, -0.1}, {"neutral", 0, 0, 0, 0, 0}, {"bearish", 0, 0, 1, 0, 0}}
	for i, got := range r.ByLean() {
		w := want[i]
		gained, growth, ok := got.Outcome()
		if got.Lean() != w.lean || got.Waiting() != w.waiting || got.Judged() != w.judged || got.NoPrice() != w.noPrice ||
			ok != (w.judged > 0) || gained != w.gained || math.Abs(growth-w.growth) > 1e-9 {
			t.Errorf("got %+v, want %+v", got, w)
		}
	}
}
