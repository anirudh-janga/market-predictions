package timeline_test

import (
	"math"
	"slices"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

func month(t *testing.T, s string) domain.Month {
	t.Helper()
	m, err := domain.ParseMonth(s)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func observe(t *testing.T, m string, value float64, lagDays int) timeline.Observation {
	t.Helper()
	mm := month(t, m)
	o, err := timeline.Observe(mm, value, mm.End().AddDays(lagDays))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func series(t *testing.T, obs ...timeline.Observation) timeline.Series {
	t.Helper()
	s, err := timeline.NewSeries("test", obs)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLaterPublicationIsAbsentFromEarlierView(t *testing.T) {
	s := series(t, observe(t, "202401", 1, 0), observe(t, "202402", 2, 45))
	end := month(t, "202402").End()

	if _, ok := s.AsOf(end.AddDays(44)).At(month(t, "202402")); ok {
		t.Error("a value was visible the day before it was published")
	}
	if m, x, ok := s.AsOf(end.AddDays(44)).Latest(); !ok || x != 1 || m != month(t, "202401") {
		t.Errorf("latest = %s, %v, %v", m, x, ok)
	}
	if x, ok := s.AsOf(end.AddDays(45)).At(month(t, "202402")); !ok || x != 2 {
		t.Errorf("on publication day got %v, %v", x, ok)
	}
	if _, _, ok := s.AsOf(month(t, "202312").End()).Latest(); ok {
		t.Error("a view from before the first publication has a value")
	}
}

func TestRevisionReplacesValueOnlyOncePublished(t *testing.T) {
	m := month(t, "202401")
	s := series(t, observe(t, "202401", 9, 100), observe(t, "202401", 5, 10), observe(t, "202402", 7, 0))
	for days, want := range map[int]float64{10: 5, 99: 5, 100: 9} {
		if x, ok := s.AsOf(m.End().AddDays(days)).At(m); !ok || x != want {
			t.Errorf("after %d days got %v, %v; want %v", days, x, ok, want)
		}
	}
}

func TestWindow(t *testing.T) {
	v := series(t,
		observe(t, "202312", 1, 0), observe(t, "202401", 2, 0), observe(t, "202403", 4, 0),
	).AsOf(month(t, "202412").End())
	if got, ok := v.Window(month(t, "202401"), 2); !ok || !slices.Equal(got, []float64{1, 2}) {
		t.Errorf("window = %v, %v", got, ok)
	}
	if _, ok := v.Window(month(t, "202403"), 2); ok {
		t.Error("a window over a missing month was returned")
	}
	if _, ok := v.Window(month(t, "202401"), -1); ok {
		t.Error("a negative window was returned")
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	m := month(t, "202401")
	if _, err := timeline.Observe(m, math.NaN(), m.End()); err == nil {
		t.Error("NaN was accepted")
	}
	if _, err := timeline.Observe(m, 1, m.End().AddDays(-1)); err == nil {
		t.Error("a month was observed before it ended")
	}
	if _, err := timeline.NewSeries("x", nil); err == nil {
		t.Error("an empty series was accepted")
	}
	same := observe(t, "202401", 1, 0)
	if _, err := timeline.NewSeries("x", []timeline.Observation{same, same}); err == nil {
		t.Error("two values for one month and day were accepted")
	}
}
