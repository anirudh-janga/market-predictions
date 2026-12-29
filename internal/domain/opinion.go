package domain

import (
	"fmt"
	"slices"
	"strings"
)

// Opinion is what an agent concluded about a company after reading the program's results
// and outside sources. No forecast uses opinions, because they were never tested.
type Opinion struct {
	ticker             Ticker
	lean, text, author string
	made               Date
}

const (
	maxOpinion = 4000
	maxAuthor  = 60
)

// Leans lists what the lean of an opinion can be.
func Leans() []string { return []string{"bullish", "neutral", "bearish"} }

// NewOpinion returns an opinion. The lean is bearish, neutral or bullish. The author is the
// program that the agent runs in.
func NewOpinion(t Ticker, lean, text, author string, made Date) (Opinion, error) {
	if leans := Leans(); !slices.Contains(leans, lean) {
		return Opinion{}, fmt.Errorf("the lean of an opinion is one of %s, not %q", strings.Join(leans, ", "), lean)
	}
	text, err := prose(text, maxOpinion)
	if err != nil {
		return Opinion{}, fmt.Errorf("an opinion %w", err)
	}
	author, err = prose(strings.ReplaceAll(author, "\n", " "), maxAuthor)
	if err != nil {
		return Opinion{}, fmt.Errorf("the author of an opinion %w", err)
	}
	return Opinion{t, lean, text, author, made}, nil
}

// Ticker returns the company that the opinion is about.
func (o Opinion) Ticker() Ticker { return o.ticker }

// Lean returns bearish, neutral or bullish.
func (o Opinion) Lean() string { return o.lean }

// Text returns the reasoning.
func (o Opinion) Text() string { return o.text }

// Author returns the program that the agent runs in.
func (o Opinion) Author() string { return o.author }

// Made returns the day of the opinion.
func (o Opinion) Made() Date { return o.made }

// Due returns the day on which the opinion is out of date and can be judged. Agents are asked
// about the next quarter.
func (o Opinion) Due() Date { return o.made.AddMonths(OneQuarter.Months()) }
