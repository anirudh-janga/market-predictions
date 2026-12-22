// Package shiller reads Robert Shiller's monthly US stock market data, which starts in
// 1871. It serves long-run validation: the published file is updated irregularly.
package shiller

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/extrame/xls"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// DefaultURL is where the workbook is published.
const DefaultURL = "http://www.econ.yale.edu/~shiller/data/ie_data.xls"

const maxWorkbook = 32 << 20

// The series in the workbook.
const (
	Price    = "shiller/price"    // average of daily closes in the month
	Dividend = "shiller/dividend" // per share, annual rate
	Earnings = "shiller/earnings" // per share, trailing year
	CPI      = "shiller/cpi"
)

// column says where a series is and how long after its month it became public. Dividends
// and earnings are interpolated between quarters, so a month's figure depends on a quarter
// that ends up to two months later and is reported some months after that.
type column struct {
	name         string
	index        int
	monthsToWait int
}

func columns() []column {
	return []column{{Price, 1, 0}, {Dividend, 2, 6}, {Earnings, 3, 6}, {CPI, 4, 1}}
}

// Fetch downloads the workbook at url and returns the observations of each series.
func Fetch(ctx context.Context, h *http.Client, url string) (map[string][]timeline.Observation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("download Shiller data: %w", err)
	}
	resp, err := h.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download Shiller data: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download Shiller data: server answered %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxWorkbook))
	if err != nil {
		return nil, fmt.Errorf("download Shiller data: %w", err)
	}
	rows, err := readSheet(b)
	if err != nil {
		return nil, fmt.Errorf("open Shiller workbook: %w", err)
	}
	out, err := Parse(rows)
	if err != nil {
		return nil, fmt.Errorf("read Shiller workbook: %w", err)
	}
	return out, nil
}

// readSheet returns the text of the first five columns of the Data sheet. The library
// panics on some malformed workbooks, which must not take the program down.
func readSheet(b []byte) (rows [][]string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("malformed workbook: %v", r)
		}
	}()
	book, err := xls.OpenReader(bytes.NewReader(b), "utf-8")
	if err != nil {
		return nil, err
	}
	// Cells are read as they would be displayed. Without number formats that is the stored
	// value in full; with them, an 1880 dividend of 0.205 would read as 0.21.
	book.Xfs, book.Formats = nil, nil
	for i := range book.NumSheets() {
		if sheet := book.GetSheet(i); sheet != nil && sheet.Name == "Data" {
			return sheetRows(sheet), nil
		}
	}
	return nil, fmt.Errorf("there is no sheet called Data")
}

func sheetRows(sheet *xls.WorkSheet) [][]string {
	var rows [][]string
	for r := range int(sheet.MaxRow) + 1 {
		row := sheet.Row(r)
		if row == nil {
			continue
		}
		text := make([]string, 5)
		for c := range text {
			text[c] = row.Col(c)
		}
		rows = append(rows, text)
	}
	return rows
}

// Parse reads rows of date, price, dividend, earnings and CPI. Rows whose first cell is
// not a date are notes and headings. Figures not yet published are blank.
func Parse(rows [][]string) (map[string][]timeline.Observation, error) {
	out := map[string][]timeline.Observation{}
	var last domain.Month
	for _, row := range rows {
		if len(row) == 0 {
			continue
		}
		m, ok := parseMonth(row[0])
		if !ok {
			continue
		}
		if len(out) > 0 && m != last.Add(1) {
			return nil, fmt.Errorf("%s follows %s", m, last)
		}
		last = m
		if err := addRow(out, m, row); err != nil {
			return nil, err
		}
	}
	for _, c := range columns() {
		if len(out[c.name]) == 0 {
			return nil, fmt.Errorf("no figures found for %s", c.name)
		}
	}
	return out, nil
}

func addRow(out map[string][]timeline.Observation, m domain.Month, row []string) error {
	for _, c := range columns() {
		if c.index >= len(row) || strings.TrimSpace(row[c.index]) == "" {
			continue
		}
		x, err := strconv.ParseFloat(strings.ReplaceAll(row[c.index], ",", ""), 64)
		if err != nil || !(x > 0) {
			return fmt.Errorf("%s: %s is %q, not a positive number", m, c.name, row[c.index])
		}
		obs, err := timeline.Observe(m, x, m.Add(c.monthsToWait).End())
		if err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
		out[c.name] = append(out[c.name], obs)
	}
	return nil
}

// parseMonth reads dates such as 1871.01. October appears as 1871.1 because the cells hold
// numbers.
func parseMonth(s string) (domain.Month, bool) {
	year, month, found := strings.Cut(strings.TrimSpace(s), ".")
	if !found || len(year) != 4 {
		return domain.Month{}, false
	}
	if month == "1" {
		month = "10"
	}
	y, errYear := strconv.Atoi(year)
	m, errMonth := strconv.Atoi(month)
	if errYear != nil || errMonth != nil || len(month) != 2 || m < 1 || m > 12 {
		return domain.Month{}, false
	}
	return domain.MonthOf(y, time.Month(m)), true
}
