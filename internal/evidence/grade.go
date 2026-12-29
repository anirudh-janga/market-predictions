// Package evidence runs the registered studies and grades what they show. The rules come
// from docs/PREREGISTRATION.md.
package evidence

// Grade is how strongly the evidence supports a model at one horizon.
type Grade int

// The grades, from weakest to strongest.
const (
	Untested     Grade = iota // no suitable data
	NotSupported              // tested, and failed
	Weak
	Moderate
	Strong
)

// Letter returns the short form: A to D, or a dash when untested.
func (g Grade) Letter() string {
	switch g {
	case Strong:
		return "A"
	case Moderate:
		return "B"
	case Weak:
		return "C"
	case NotSupported:
		return "D"
	default:
		return "-"
	}
}

// String returns the grade in words.
func (g Grade) String() string {
	switch g {
	case Strong:
		return "strong"
	case Moderate:
		return "moderate"
	case Weak:
		return "weak"
	case NotSupported:
		return "not supported"
	default:
		return "untested"
	}
}

// Weight returns how much a model with this grade counts in a forecast.
func (g Grade) Weight() float64 {
	switch g {
	case Strong:
		return 1
	case Moderate:
		return 0.75
	case Weak:
		return 0.25
	default:
		return 0
	}
}

// developmentP is the threshold fixed by the registration.
const developmentP = 0.05

// Grade applies the registered rules. It is always worked out from the figures and never
// stored, so a finding cannot carry a grade it did not earn.
func (f Finding) Grade() Grade {
	switch {
	case f.Development == (Development{}):
		return Untested
	case !f.promising():
		return NotSupported // whatever the holdout would show
	case f.Holdout == nil:
		return Untested
	case f.Holdout.RSquared <= 0, f.losesAfterCosts():
		return NotSupported
	default:
		return Weak // the most that can be earned until there are 60 months of data after 2026-12
	}
}

// promising reports whether the model passed development, which every grade above not
// supported needs.
func (f Finding) promising() bool {
	return f.Development.RSquared > 0 && f.Development.HolmPValue < developmentP
}

// losesAfterCosts reports whether holding what the model favours would have earned less than
// the market since 2007.
func (f Finding) losesAfterCosts() bool { return f.Economics != nil && f.Economics.AnnualExcess <= 0 }
