// Package cboe reads the VIX, the volatility that options on the S&P 500 imply.
//
// The index belongs to Cboe. The file is downloaded for the studies and not redistributed.
package cboe

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// DefaultURL is where Cboe publishes the history of its indices.
const DefaultURL = "https://cdn.cboe.com/api/global/us_indices/daily_prices"

const maxFile = 4 << 20

// VIX returns the yearly volatility implied at the last close of each month that is over.
func VIX(ctx context.Context, h *http.Client, url string) ([]timeline.Observation, error) {
	out, err := vix(ctx, h, strings.TrimSuffix(url, "/")+"/VIX_History.csv")
	if err != nil {
		return nil, fmt.Errorf("VIX from Cboe: %w", err)
	}
	return out, nil
}

func vix(ctx context.Context, h *http.Client, url string) ([]timeline.Observation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := h.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("server answered %s", resp.Status)
	}
	return parse(io.LimitReader(resp.Body, maxFile))
}

// closing is the index at the end of a day.
type closing struct {
	day    domain.Date
	points float64
}

func parse(r io.Reader) ([]timeline.Observation, error) {
	rows, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 || !slices.Equal(rows[0], []string{"DATE", "OPEN", "HIGH", "LOW", "CLOSE"}) {
		return nil, fmt.Errorf("not a history of an index")
	}
	days := make([]closing, len(rows)-1)
	for i, row := range rows[1:] {
		day, err := time.Parse("01/02/2006", row[0])
		if err != nil {
			return nil, err
		}
		points, err := strconv.ParseFloat(row[4], 64)
		if err != nil || !(points > 0) {
			return nil, fmt.Errorf("%s: %q is not a level of the index", row[0], row[4])
		}
		days[i] = closing{domain.DateOf(day), points}
	}
	slices.SortFunc(days, func(a, b closing) int { return a.day.Compare(b.day) })
	return monthEnds(days)
}

// monthEnds keeps the last day of each month but the latest, which may not be over.
func monthEnds(days []closing) ([]timeline.Observation, error) {
	var out []timeline.Observation
	for i, d := range days[:len(days)-1] {
		m := d.day.Month()
		if days[i+1].day.Month() == m {
			continue
		}
		o, err := timeline.Observe(m, d.points/100, m.End())
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}
