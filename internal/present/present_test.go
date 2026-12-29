package present_test

import (
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/present"
)

func TestDollars(t *testing.T) {
	for usd, want := range map[float64]string{950: "$950", 2.5e6: "$2.5 million", 3e9: "$3.0 billion", 6.2e12: "$6.2 trillion"} {
		if got := present.Dollars(usd); got != want {
			t.Errorf("Dollars(%v) = %s, want %s", usd, got, want)
		}
	}
}
