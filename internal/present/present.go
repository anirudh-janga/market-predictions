// Package present writes figures as short plain text for the terminal interface.
package present

import (
	"fmt"
	"math"
	"strings"
)

// Percent writes a fraction as a percentage with its sign.
func Percent(x float64) string { return fmt.Sprintf("%+.1f%%", 100*x) }

// Chance writes a probability in whole percent.
func Chance(p float64) string { return fmt.Sprintf("%.0f%%", 100*p) }

// Dollars writes a large amount in millions, billions or trillions.
func Dollars(usd float64) string {
	for _, unit := range []struct {
		size float64
		name string
	}{{1e12, "trillion"}, {1e9, "billion"}, {1e6, "million"}} {
		if usd >= unit.size {
			return fmt.Sprintf("$%.1f %s", usd/unit.size, unit.name)
		}
	}
	return fmt.Sprintf("$%.0f", usd)
}

// Meter draws a lean from -1 to +1 on a line of the given width.
func Meter(lean float64, width int) string {
	width = max(width, 3)
	at := int(math.Round((min(max(lean, -1), 1) + 1) / 2 * float64(width-1)))
	return strings.Repeat("─", at) + "●" + strings.Repeat("─", width-1-at)
}
