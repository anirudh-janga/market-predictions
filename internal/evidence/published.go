package evidence

import (
	"bytes"
	_ "embed" // for the results
)

//go:embed results.json
var results []byte

// Published returns the results that ship with the program.
func Published() (Report, error) { return Read(bytes.NewReader(results)) }
