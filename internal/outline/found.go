package outline

import (
	"fmt"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

// FoundSince says what agents stored between an earlier state and this one. It is empty if
// they stored nothing.
func (s State) FoundSince(earlier State) string {
	var out []string
	for _, c := range s.Companies {
		if all := s.Opinions[c.Ticker]; len(all) > len(earlier.Opinions[c.Ticker]) {
			out = append(out, fmt.Sprintf("%s opinion on %s", all[0].Lean, c.Ticker))
		}
		if len(s.Notes[c.Ticker]) > len(earlier.Notes[c.Ticker]) {
			out = append(out, "note on "+c.Ticker)
		}
	}
	if len(s.Notes[app.USMarket]) > len(earlier.Notes[app.USMarket]) {
		out = append(out, "note on the US market")
	}
	if len(out) == 0 {
		return ""
	}
	return "New from an agent · " + strings.Join(out, " · ")
}
