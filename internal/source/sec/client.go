// Package sec reads company accounts from the US Securities and Exchange Commission.
package sec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// Where the SEC publishes accounts, and the list that maps tickers to companies.
const (
	DefaultDataURL = "https://data.sec.gov"
	DefaultListURL = "https://www.sec.gov/files/company_tickers.json"
)

// ErrNeedsContact means the SEC will not serve the request to a client that gives no
// contact address.
var ErrNeedsContact = errors.New("the SEC serves its list of tickers only to clients that give a contact address")

// ErrUnknownCompany means the SEC has no such company.
var ErrUnknownCompany = errors.New("the SEC knows no such company")

// maxResponse is several times the size of the largest company's accounts.
const maxResponse = 128 << 20

// Client reads from the SEC.
type Client struct {
	http             *http.Client
	dataURL, listURL string
	contact          string
}

// NewClient returns a client. The SEC asks automated clients who they are: contact is an
// address the user chose to give, or empty. It is sent to the SEC and nowhere else.
func NewClient(h *http.Client, dataURL, listURL, contact string) *Client {
	return &Client{h, strings.TrimSuffix(dataURL, "/"), listURL, contact}
}

// Company identifies a company.
type Company struct {
	cik     domain.CIK
	name    string
	tickers []domain.Ticker
}

// NewCompany describes a company and the symbols of its listed shares, the main one first.
func NewCompany(cik domain.CIK, name string, tickers ...domain.Ticker) Company {
	return Company{cik, name, slices.Clone(tickers)}
}

// CIK returns the number the SEC gave the company.
func (c Company) CIK() domain.CIK { return c.cik }

// Name returns the registered name.
func (c Company) Name() string { return c.name }

// Tickers returns the symbols of its listed shares, the main one first.
func (c Company) Tickers() []domain.Ticker { return slices.Clone(c.tickers) }

// Company returns the company with the given number.
func (c *Client) Company(ctx context.Context, cik domain.CIK) (Company, error) {
	var body struct {
		Name    string
		Tickers []string
	}
	if err := c.get(ctx, fmt.Sprintf("%s/submissions/CIK%s.json", c.dataURL, cik), &body); err != nil {
		return Company{}, fmt.Errorf("company %s: %w", cik, err)
	}
	out := Company{cik: cik, name: body.Name}
	for _, s := range body.Tickers {
		if t, err := domain.NewTicker(s); err == nil { // symbols of odd securities are left out
			out.tickers = append(out.tickers, t)
		}
	}
	return out, nil
}

// Find returns the number of the company with the given ticker.
func (c *Client) Find(ctx context.Context, t domain.Ticker) (domain.CIK, error) {
	if c.contact == "" {
		return domain.CIK{}, ErrNeedsContact
	}
	var list map[string]struct {
		CIK    int64  `json:"cik_str"`
		Ticker string `json:"ticker"`
	}
	if err := c.get(ctx, c.listURL, &list); err != nil {
		return domain.CIK{}, fmt.Errorf("list of tickers: %w", err)
	}
	for _, entry := range list {
		if strings.EqualFold(entry.Ticker, t.String()) {
			return domain.ParseCIK(fmt.Sprint(entry.CIK))
		}
	}
	return domain.CIK{}, fmt.Errorf("%s: %w", t, ErrUnknownCompany)
}

func (c *Client) get(ctx context.Context, url string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", strings.TrimSpace("marketpred/1.0 "+c.contact))
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrUnknownCompany
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("the SEC answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(into)
}
