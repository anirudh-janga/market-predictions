package quotes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// DefaultNasdaqURL is the address behind the price tables on nasdaq.com. It is not a
// documented service, so it may change or refuse without notice. It dropped every connection
// from the cloud machines used for development; ReadCSV is the fallback.
const DefaultNasdaqURL = "https://api.nasdaq.com/api/quote"

const maxResponse = 16 << 20

// Nasdaq reads prices from nasdaq.com.
type Nasdaq struct {
	http *http.Client
	url  string
}

// NewNasdaq returns a client of the service at url.
func NewNasdaq(h *http.Client, url string) *Nasdaq { return &Nasdaq{h, strings.TrimSuffix(url, "/")} }

// Fetch returns the closing prices of a share from first to last, adjusted for splits.
func (n *Nasdaq) Fetch(ctx context.Context, t domain.Ticker, first, last domain.Date) ([]domain.Quote, error) {
	out, err := n.fetch(ctx, t, first, last)
	if err != nil {
		return nil, fmt.Errorf("prices of %s from Nasdaq: %w", t, err)
	}
	return out, nil
}

func (n *Nasdaq) fetch(ctx context.Context, t domain.Ticker, first, last domain.Date) ([]domain.Quote, error) {
	query := url.Values{
		"assetclass": {"stocks"}, "limit": {"9999"},
		"fromdate": {first.String()}, "todate": {last.String()},
	}
	symbol := strings.ReplaceAll(t.String(), "-", ".") // the SEC writes BRK-B, Nasdaq BRK.B
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/%s/historical?%s", n.url, url.PathEscape(symbol), query.Encode()), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := n.http.Do(req)
	if failed, ok := errors.AsType[*url.Error](err); ok {
		err = failed.Err // without the long address, which hides the reason
	}
	if err != nil {
		return nil, fmt.Errorf("no answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the service answered %s", resp.Status)
	}
	var body struct {
		Data *struct {
			TradesTable struct {
				Rows []struct{ Date, Close string }
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&body); err != nil {
		return nil, err
	}
	if body.Data == nil || len(body.Data.TradesTable.Rows) == 0 {
		return nil, fmt.Errorf("no prices for this symbol")
	}
	var out []domain.Quote
	for _, row := range body.Data.TradesTable.Rows {
		q, err := parseQuote(row.Date, row.Close)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, nil
}
