package timeline

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Library is a set of series that, like a Series, can only be read as of a date.
type Library struct{ series map[string]Series }

// NewLibrary collects series under their names.
func NewLibrary(series ...Series) (Library, error) {
	l := Library{make(map[string]Series, len(series))}
	for _, s := range series {
		if _, exists := l.series[s.name]; exists {
			return Library{}, fmt.Errorf("series %s was given twice", s.name)
		}
		l.series[s.name] = s
	}
	return l, nil
}

// AsOf returns a reader of what the public could know on the given day.
func (l Library) AsOf(day domain.Date) Reader { return Reader{l, day} }

// Reader reads several series as they stood on one day.
type Reader struct {
	library Library
	day     domain.Date
}

// At returns the value of a series for a month, if the series exists and it was public.
func (r Reader) At(name string, m domain.Month) (float64, bool) {
	s, ok := r.library.series[name]
	if !ok {
		return 0, false
	}
	return s.AsOf(r.day).At(m)
}

// Window returns the n values of a series ending at last, oldest first, if all were
// public.
func (r Reader) Window(name string, last domain.Month, n int) ([]float64, bool) {
	s, ok := r.library.series[name]
	if !ok {
		return nil, false
	}
	return s.AsOf(r.day).Window(last, n)
}

// Latest returns the most recent month of a series that was public, and its value.
func (r Reader) Latest(name string) (domain.Month, float64, bool) {
	s, ok := r.library.series[name]
	if !ok {
		return domain.Month{}, 0, false
	}
	return s.AsOf(r.day).Latest()
}

// Earlier returns a reader of what was public on a day before this reader's, or this reader
// if the day is later: a reader can never be made to see more.
func (r Reader) Earlier(day domain.Date) Reader {
	if day.After(r.day) {
		return r
	}
	return Reader{r.library, day}
}
