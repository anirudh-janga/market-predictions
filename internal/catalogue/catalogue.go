// Package catalogue is a list of well-known companies to choose from, by sector and group.
// It ships with the program, so that browsing needs no download.
package catalogue

import (
	"bytes"
	_ "embed" // for the list
	"encoding/csv"
	"errors"
	"fmt"
	"io"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

//go:embed companies.csv
var companies []byte

// Entry is a company and its place in the list.
type Entry struct {
	sector, group string
	listing       domain.Listing
	about         string
}

// Sector returns the part of the economy, such as Technology.
func (e Entry) Sector() string { return e.sector }

// Group returns the kind of company within the sector, such as Chips.
func (e Entry) Group() string { return e.group }

// Listing returns the company's ticker, SEC number and everyday name.
func (e Entry) Listing() domain.Listing { return e.listing }

// About says in a few words what the company does.
func (e Entry) About() string { return e.about }

// Published returns the list that ships with the program, in the order to show it.
func Published() ([]Entry, error) { return Read(bytes.NewReader(companies)) }

// Read reads a list with the columns sector, group, ticker, cik, name and about, after a
// line that names them. It refuses empty fields and a ticker that comes twice.
func Read(r io.Reader) ([]Entry, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("list of companies: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("list of companies: the line that names the columns is missing")
	}
	seen := map[domain.Ticker]bool{}
	var out []Entry
	for _, row := range rows[1:] {
		e, err := parse(row)
		if err != nil {
			return nil, fmt.Errorf("list of companies: %w", err)
		}
		t := e.listing.Ticker()
		if seen[t] {
			return nil, fmt.Errorf("list of companies: %s comes twice", t)
		}
		seen[t] = true
		out = append(out, e)
	}
	return out, nil
}

func parse(row []string) (Entry, error) {
	if len(row) != 6 {
		return Entry{}, fmt.Errorf("%q has %d fields, not 6", row, len(row))
	}
	for _, field := range row {
		if field == "" {
			return Entry{}, fmt.Errorf("%q has an empty field", row)
		}
	}
	t, err := domain.NewTicker(row[2])
	if err != nil {
		return Entry{}, err
	}
	cik, err := domain.ParseCIK(row[3])
	if err != nil {
		return Entry{}, fmt.Errorf("%s: %w", t, err)
	}
	return Entry{row[0], row[1], domain.NewListing(t, cik, row[4]), row[5]}, nil
}
