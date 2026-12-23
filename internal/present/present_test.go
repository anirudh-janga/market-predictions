package present_test

import (
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/present"
)

func TestMeterStaysInItsWidth(t *testing.T) {
	for lean, want := range map[float64]string{-9: "●────", -1: "●────", 0: "──●──", 1: "────●", 9: "────●"} {
		if got := present.Meter(lean, 5); got != want {
			t.Errorf("Meter(%v) = %s, want %s", lean, got, want)
		}
	}
}

func TestDollars(t *testing.T) {
	for usd, want := range map[float64]string{950: "$950", 2.5e6: "$2.5 million", 3e9: "$3.0 billion", 6.2e12: "$6.2 trillion"} {
		if got := present.Dollars(usd); got != want {
			t.Errorf("Dollars(%v) = %s, want %s", usd, got, want)
		}
	}
}

func TestReviewShowsWhatIsMissing(t *testing.T) {
	growth, inside := -0.4, false
	text := present.Review(app.Review{Notice: app.Notice, Judged: 1, NoPrice: 1, Items: []app.Result{
		{Ticker: "EXM", Status: "judged", Growth: &growth, Inside: &inside},
		{Ticker: "GONE", Status: "due, but there is no price"},
	}})
	for _, want := range []string{app.Notice, "1 due without a price", "-40.0%", "outside", "due, but there is no price"} {
		if !strings.Contains(text, want) {
			t.Errorf("the text lacks %q:\n%s", want, text)
		}
	}
}
