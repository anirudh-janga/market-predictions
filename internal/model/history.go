// Package model defines how forecasts are made: the examples a model may learn from, the
// contract every model meets, and the models themselves.
package model

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Feature names something known when a forecast is made.
type Feature string

// Case is a situation to forecast: an asset, and what was known about it.
type Case struct {
	asset    string
	features map[Feature]float64
}

// NewCase describes a situation. Every feature must be finite.
func NewCase(asset string, features map[Feature]float64) (Case, error) {
	for f, x := range features {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return Case{}, fmt.Errorf("%s: feature %s is %v", asset, f, x)
		}
	}
	return Case{asset, maps.Clone(features)}, nil
}

// Asset returns the name of the asset.
func (c Case) Asset() string { return c.asset }

// Feature returns a feature, or an error naming the one that is missing.
func (c Case) Feature(f Feature) (float64, error) {
	x, ok := c.features[f]
	if !ok {
		return 0, fmt.Errorf("%s has no feature %s", c.asset, f)
	}
	return x, nil
}

// Span is when a forecast was made, when its outcome ended, and when that outcome was
// fully published.
type Span struct{ origin, end, known domain.Month }

// NewSpan returns a span, or an error unless the months come in that order.
func NewSpan(origin, end, known domain.Month) (Span, error) {
	if end.Sub(origin) < 1 || known.Sub(end) < 0 {
		return Span{}, fmt.Errorf("a forecast from %s cannot end in %s and be known in %s", origin, end, known)
	}
	return Span{origin, end, known}, nil
}

// Origin returns the month at whose end the forecast was made.
func (s Span) Origin() domain.Month { return s.origin }

// End returns the last month of the outcome.
func (s Span) End() domain.Month { return s.end }

// Known returns the month in which the whole outcome was public.
func (s Span) Known() domain.Month { return s.known }

// Example is a case whose outcome has since happened.
type Example struct {
	Case
	Span
	outcome float64
}

// NewExample pairs a case with its outcome.
func NewExample(c Case, s Span, outcome float64) (Example, error) {
	if math.IsNaN(outcome) || math.IsInf(outcome, 0) {
		return Example{}, fmt.Errorf("%s from %s: outcome is %v", c.asset, s.origin, outcome)
	}
	return Example{c, s, outcome}, nil
}

// Outcome returns what happened.
func (e Example) Outcome() float64 { return e.outcome }

// History is every example of a study in order of time. It does not hand them out: a
// caller asks what was known by a month and gets a Training set.
type History struct{ examples []Example }

// NewHistory orders the examples. It requires outcomes to become known in the order the
// forecasts were made, which makes "known by" a cut at one point. Forecasts made in the
// same month must end in the same month, so that a month falls in one window or another.
func NewHistory(examples []Example) (History, error) {
	if len(examples) == 0 {
		return History{}, fmt.Errorf("a history needs examples")
	}
	sorted := append([]Example(nil), examples...)
	slices.SortStableFunc(sorted, func(a, b Example) int {
		return cmp.Or(a.origin.Sub(b.origin), a.known.Sub(b.known))
	})
	for i := 1; i < len(sorted); i++ {
		if sorted[i].origin == sorted[i-1].origin && sorted[i].end != sorted[i-1].end {
			return History{}, fmt.Errorf("forecasts from %s end in both %s and %s",
				sorted[i].origin, sorted[i-1].end, sorted[i].end)
		}
		if sorted[i].known.Sub(sorted[i-1].known) < 0 {
			return History{}, fmt.Errorf("the outcome from %s was known before the one from %s",
				sorted[i].origin, sorted[i-1].origin)
		}
	}
	return History{sorted}, nil
}

// KnownBy returns the examples whose outcomes were public by the end of month m.
func (h History) KnownBy(m domain.Month) Training {
	n := sort.Search(len(h.examples), func(i int) bool { return h.examples[i].known.Sub(m) > 0 })
	return Training{h.examples[:n:n]}
}

// Origins returns the months in which forecasts were made, in order.
func (h History) Origins() []domain.Month { return origins(h.examples) }

// At returns the examples whose forecasts were made in month m, for scoring.
func (h History) At(m domain.Month) []Example {
	return append([]Example(nil), between(h.examples, m, m.Add(1))...)
}

// Training is a set of examples that were all known at one time. Only History makes one.
type Training struct{ examples []Example }

// Len returns the number of examples.
func (t Training) Len() int { return len(t.examples) }

// Outcomes returns what happened in each example, in order of time.
func (t Training) Outcomes() []float64 {
	out := make([]float64, len(t.examples))
	for i, e := range t.examples {
		out[i] = e.outcome
	}
	return out
}

// Includes reports whether anything can have been learned about the asset.
func (t Training) Includes(asset string) bool {
	return slices.ContainsFunc(t.examples, func(e Example) bool { return e.asset == asset })
}

// Months returns the number of different months in which the forecasts were made.
func (t Training) Months() int { return len(origins(t.examples)) }

// holdBack splits off the last third of the months for scoring settings. The first part
// keeps only outcomes that were known when the scored forecasts began. An asset that
// entered later is not scored, because nothing could have been learned about it.
func (t Training) holdBack() (fit, score Training) {
	months := origins(t.examples)
	if len(months) < 3 {
		return Training{}, Training{}
	}
	start := months[len(months)-len(months)/3]
	last := months[len(months)-1]
	fit = History(t).KnownBy(start)
	for _, e := range between(t.examples, start, last.Add(1)) {
		if fit.Includes(e.asset) {
			score.examples = append(score.examples, e)
		}
	}
	return fit, score
}

func origins(examples []Example) []domain.Month {
	var out []domain.Month
	for _, e := range examples {
		if len(out) == 0 || out[len(out)-1] != e.origin {
			out = append(out, e.origin)
		}
	}
	return out
}

// between returns the examples with origin from first up to but not including end.
func between(examples []Example, first, end domain.Month) []Example {
	i := sort.Search(len(examples), func(i int) bool { return examples[i].origin.Sub(first) >= 0 })
	j := sort.Search(len(examples), func(i int) bool { return examples[i].origin.Sub(end) >= 0 })
	return examples[i:j:j]
}
