package evidence

import (
	"bytes"
	_ "embed" // for the results files
	"fmt"
)

//go:embed results.json
var results []byte

// volatilityResults are kept apart, because the first results are final.
//
//go:embed volatility.json
var volatilityResults []byte

// First returns the results of the first registration.
func First() (Report, error) { return Read(bytes.NewReader(results)) }

// Published returns all results that ship with the program.
func Published() (Report, error) {
	out, err := First()
	if err != nil {
		return Report{}, err
	}
	later, err := Read(bytes.NewReader(volatilityResults))
	if err != nil {
		return Report{}, fmt.Errorf("volatility: %w", err)
	}
	out.Findings = append(out.Findings, later.Findings...)
	out.FailedFits = later.FailedFits
	return out, nil
}
