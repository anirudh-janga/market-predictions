package present_test

import (
	"testing"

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
