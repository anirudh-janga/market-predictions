package domain

import "errors"

// Attempt is one try to update the data from a source.
type Attempt struct {
	source, problem string
	day             Date
	added           int
}

// NewAttempt returns what a try did. The problem is empty if it worked. A try that failed
// may have added some figures first.
func NewAttempt(source string, day Date, added int, problem string) (Attempt, error) {
	if source == "" || added < 0 {
		return Attempt{}, errors.New("an attempt needs a source, and cannot add fewer than no figures")
	}
	return Attempt{source, problem, day, added}, nil
}

// Source returns the name of the source.
func (a Attempt) Source() string { return a.source }

// Day returns when it was tried.
func (a Attempt) Day() Date { return a.day }

// Added returns how many figures were new or changed.
func (a Attempt) Added() int { return a.added }

// Problem returns why it failed, or nothing if it worked.
func (a Attempt) Problem() string { return a.problem }

// History is the last attempt at a source, and the last one that worked.
type History struct {
	Attempt
	updated Date
	ever    bool
}

// NewHistory returns the history of a source that was last updated on the given day, or
// never if there is none. An attempt that worked is itself the last update.
func NewHistory(last Attempt, updated *Date) History {
	switch {
	case last.problem == "":
		return History{last, last.day, true}
	case updated == nil:
		return History{Attempt: last}
	default:
		return History{last, *updated, true}
	}
}

// Updated returns the day of the last attempt that worked, if one ever did.
func (h History) Updated() (Date, bool) { return h.updated, h.ever }
