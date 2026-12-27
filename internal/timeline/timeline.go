// Package timeline holds monthly series that can only be read as of a date.
//
// Every observation records the day it became public. A Series has no method that returns
// its values: callers must first choose a date with AsOf, and the View they get back does
// not contain anything published later. Look-ahead therefore needs a deliberate act, not
// just a mistake.
package timeline

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Observation is one published value describing one month.
type Observation struct {
	month  domain.Month
	value  float64
	public domain.Date
}

// Observe records that value, describing month, became public on the given day. Nothing
// can be known about a whole month before it ends.
func Observe(month domain.Month, value float64, public domain.Date) (Observation, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return Observation{}, fmt.Errorf("%s: value %v is not finite", month, value)
	}
	if public.Before(month.End()) {
		return Observation{}, fmt.Errorf("%s: cannot be public on %s, before the month ended", month, public)
	}
	return Observation{month, value, public}, nil
}

// Month returns the month described.
func (o Observation) Month() domain.Month { return o.month }

// Value returns the published value.
func (o Observation) Value() float64 { return o.value }

// Public returns the day the value became public.
func (o Observation) Public() domain.Date { return o.public }

// Name identifies a series.
type Name string

// Series is a monthly series with its publication history. A month may have several
// observations when a figure was revised.
type Series struct {
	name Name
	obs  []Observation // ordered by month, then by publication
}

// NewSeries builds a series from observations in any order. It rejects two values for the
// same month published on the same day, because neither could be preferred.
func NewSeries(name Name, obs []Observation) (Series, error) {
	if name == "" {
		return Series{}, fmt.Errorf("a series needs a name")
	}
	if len(obs) == 0 {
		return Series{}, fmt.Errorf("series %s has no observations", name)
	}
	sorted := slices.Clone(obs)
	slices.SortFunc(sorted, func(a, b Observation) int {
		return cmp.Or(a.month.Sub(b.month), a.public.Compare(b.public))
	})
	for i := 1; i < len(sorted); i++ {
		if sorted[i].month == sorted[i-1].month && sorted[i].public == sorted[i-1].public {
			return Series{}, fmt.Errorf("series %s has two values for %s published on %s",
				name, sorted[i].month, sorted[i].public)
		}
	}
	return Series{name, sorted}, nil
}

// Name returns the name of the series.
func (s Series) Name() Name { return s.name }

// Span returns the first and last month described. It reveals the extent of the data and
// none of its values.
func (s Series) Span() (first, last domain.Month) {
	return s.obs[0].month, s.obs[len(s.obs)-1].month
}

// AsOf returns what the public could read on the given day.
func (s Series) AsOf(day domain.Date) View { return View{s, day} }

// View is a series as it stood on one day.
type View struct {
	series Series
	day    domain.Date
}

// Day returns the day the view describes.
func (v View) Day() domain.Date { return v.day }

// At returns the latest value for a month that was public on the view's day.
func (v View) At(m domain.Month) (float64, bool) {
	obs := v.series.obs
	// The first observation of the following month bounds this month's revisions.
	end, _ := slices.BinarySearchFunc(obs, m.Add(1), func(o Observation, m domain.Month) int {
		return o.month.Sub(m)
	})
	for i := end - 1; i >= 0 && obs[i].month == m; i-- {
		if !obs[i].public.After(v.day) {
			return obs[i].value, true
		}
	}
	return 0, false
}

// Window returns the n values of consecutive months ending at last, oldest first. It
// reports false if any of them was not public.
func (v View) Window(last domain.Month, n int) ([]float64, bool) {
	if n <= 0 {
		return nil, false
	}
	out := make([]float64, n)
	for i := range out {
		x, ok := v.At(last.Add(i - n + 1))
		if !ok {
			return nil, false
		}
		out[i] = x
	}
	return out, true
}

// Latest returns the most recent month with a public value, and that value.
func (v View) Latest() (domain.Month, float64, bool) {
	for i := len(v.series.obs) - 1; i >= 0; i-- {
		if o := v.series.obs[i]; !o.public.After(v.day) {
			return o.month, o.value, true
		}
	}
	return domain.Month{}, 0, false
}
