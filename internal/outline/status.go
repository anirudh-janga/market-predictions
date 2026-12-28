package outline

import (
	"fmt"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// StatusLine says how old the data is and whether the worker can calculate.
func (s State) StatusLine() string {
	line := age(s.Status.Data) + " · " + worker(s.Status.Worker)
	if s.Status.Needs != "" {
		line += " · " + tree.Failed.String() + " prices need a token, press t"
	}
	return line
}

func age(f app.Freshness) string {
	text := "data not updated yet"
	switch {
	case f.Known && f.Days <= 0:
		text = "data updated today"
	case f.Known && f.Days == 1:
		text = "data up to 1 day old"
	case f.Known:
		text = fmt.Sprintf("data up to %d days old", f.Days)
	}
	parts := []string{freshness(f).String() + " " + text}
	if f.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d of %d sources failed", f.Failed, f.Sources))
	}
	if f.Known && f.Untried > 0 {
		parts = append(parts, fmt.Sprintf("%d of %d not updated yet", f.Untried, f.Sources))
	}
	return strings.Join(parts, " · ")
}

func freshness(f app.Freshness) tree.Status {
	switch {
	case f.Failed > 0:
		return tree.Failed
	case f.Known:
		return tree.Ready
	default:
		return tree.Empty
	}
}

func worker(s compute.State) string {
	switch s {
	case compute.Busy:
		return tree.Working.String() + " worker busy"
	case compute.Ready:
		return tree.Ready.String() + " worker ready"
	case compute.Failed:
		return tree.Failed.String() + " worker failed"
	case compute.Unavailable:
		return tree.Failed.String() + " worker not available"
	default:
		return tree.Empty.String() + " worker starts when needed"
	}
}
