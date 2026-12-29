package outline

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// Fact is a short statement about how something is doing. One without a status adds to the
// fact before it.
type Fact struct {
	Status tree.Status
	Text   string
}

// Health says how old the data is and whether the worker can calculate.
func (s State) Health() []Fact {
	facts := append(age(s.Status.Data), worker(s.Status.Worker))
	if s.Status.Needs != "" {
		facts = append(facts, Fact{tree.Failed, "prices need a token, press t"})
	}
	return facts
}

func age(f app.Freshness) []Fact {
	text := "data not updated yet"
	switch {
	case f.Known && f.Days <= 0:
		text = "data updated today"
	case f.Known && f.Days == 1:
		text = "data up to 1 day old"
	case f.Known:
		text = fmt.Sprintf("data up to %d days old", f.Days)
	}
	facts := []Fact{{freshness(f), text}}
	if f.Failed > 0 {
		facts = append(facts, Fact{Text: fmt.Sprintf("%d of %d sources failed", f.Failed, f.Sources)})
	}
	if f.Known && f.Untried > 0 {
		facts = append(facts, Fact{Text: fmt.Sprintf("%d of %d not updated yet", f.Untried, f.Sources)})
	}
	return facts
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

func worker(s compute.State) Fact {
	switch s {
	case compute.Busy:
		return Fact{tree.Working, "worker busy"}
	case compute.Ready:
		return Fact{tree.Ready, "worker ready"}
	case compute.Failed:
		return Fact{tree.Failed, "worker failed"}
	case compute.Unavailable:
		return Fact{tree.Failed, "worker not available"}
	default:
		return Fact{tree.Empty, "worker starts when needed"}
	}
}
