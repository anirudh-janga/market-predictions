// Package quotes reads daily closing prices, from a file the user has or from Nasdaq.
package quotes

import (
	"bufio"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// ReadCSV reads prices from a table with a header. It finds the columns by name: "date",
// and "close", "close/last" or "price". That covers the files most sites offer. Prices
// should be adjusted for splits but not for dividends.
func ReadCSV(r io.Reader) ([]domain.Quote, error) {
	text := bufio.NewReader(r)
	if mark, err := text.Peek(3); err == nil && string(mark) == "\ufeff" {
		_, _ = text.Discard(3) // some programs begin files with this mark
	}
	table := csv.NewReader(text)
	table.TrimLeadingSpace = true
	header, err := table.Read()
	if err != nil {
		return nil, fmt.Errorf("read prices: header: %w", err)
	}
	day, closing := findColumn(header, "date"), findColumn(header, "close", "close/last", "price")
	if day < 0 || closing < 0 {
		return nil, fmt.Errorf("read prices: the header %q needs the columns date and close", header)
	}
	var out []domain.Quote
	for {
		row, err := table.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read prices: %w", err)
		}
		q, err := parseQuote(row[day], row[closing])
		if err != nil {
			line, _ := table.FieldPos(day)
			return nil, fmt.Errorf("read prices: line %d: %w", line, err)
		}
		out = append(out, q)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("read prices: the table is empty")
	}
	return out, nil
}

func findColumn(header []string, names ...string) int {
	return slices.IndexFunc(header, func(cell string) bool {
		return slices.Contains(names, strings.ToLower(strings.TrimSpace(cell)))
	})
}

// parseQuote reads a day as 2026-01-31 or, as Nasdaq and other US sites write it,
// 01/31/2026; and a price with or without a dollar sign and thousands separators.
func parseQuote(day, price string) (domain.Quote, error) {
	d, err := domain.ParseDate(strings.TrimSpace(day))
	if err != nil {
		t, errUS := time.Parse("01/02/2006", strings.TrimSpace(day))
		if errUS != nil {
			return domain.Quote{}, err
		}
		d = domain.DateOf(t)
	}
	usd, err := strconv.ParseFloat(strings.NewReplacer("$", "", ",", "", " ", "").Replace(price), 64)
	if err != nil {
		return domain.Quote{}, fmt.Errorf("price %q is not a number", price)
	}
	p, err := domain.NewPrice(usd)
	if err != nil {
		return domain.Quote{}, err
	}
	return domain.NewQuote(d, p), nil
}
