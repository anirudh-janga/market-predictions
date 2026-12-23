package domain

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Calculation is the stored result of a calculation. Its key stands for everything that
// went in, so the same key means the same result.
type Calculation struct {
	kind, subject, key string
	made               Date
	result             []byte
}

// NewCalculation returns a calculation. The subject is what it was about, such as a
// ticker, and the result must be JSON.
func NewCalculation(kind, subject, key string, made Date, result []byte) (Calculation, error) {
	if kind == "" || subject == "" || key == "" {
		return Calculation{}, fmt.Errorf("a calculation needs a kind, a subject and a key")
	}
	if !json.Valid(result) {
		return Calculation{}, fmt.Errorf("the result of %s for %s is not JSON", kind, subject)
	}
	return Calculation{kind, subject, key, made, slices.Clone(result)}, nil
}

// Kind returns which calculation it was.
func (c Calculation) Kind() string { return c.kind }

// Subject returns what it was about.
func (c Calculation) Subject() string { return c.subject }

// Key identifies everything that went in.
func (c Calculation) Key() string { return c.key }

// Made returns the day of the calculation.
func (c Calculation) Made() Date { return c.made }

// Result returns the result as JSON.
func (c Calculation) Result() []byte { return slices.Clone(c.result) }
