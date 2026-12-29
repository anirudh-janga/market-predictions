// Package options reads from Market Data (marketdata.app) what option prices imply about
// how much a share will move. Its data is for personal use and is not redistributed.
package options

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// DefaultURL is the address of the service described at https://www.marketdata.app/docs/api.
const DefaultURL = "https://api.marketdata.app/v1"

const maxResponse = 16 << 20

// Client reads option prices without an account, for which the service answers about Apple
// alone.
type Client struct {
	http *http.Client
	url  string
}

// NewClient returns a client of the service at url.
func NewClient(h *http.Client, url string) *Client { return &Client{h, strings.TrimSuffix(url, "/")} }

// errNoDay means that there are no prices of a day, because the market was closed.
var errNoDay = errors.New("no option prices of this day")

// errNothingNear means that no options of the day end in about three months.
var errNothingNear = errors.New("no options that end in about three months")

// staleDays is how old prices may be, as registered in docs/PREREGISTRATION.md.
const staleDays = 7

// implied returns the yearly volatility that options imply for the quarter after the last day
// of prices up to the given one.
func (c *Client) implied(ctx context.Context, until domain.Date) (float64, error) {
	for back := range staleDays + 1 {
		yearly, err := c.impliedOn(ctx, until.AddDays(-back))
		if !errors.Is(err, errNoDay) {
			return yearly, err
		}
	}
	return 0, fmt.Errorf("no option prices in the week up to %s", until)
}

// chain is a table of option contracts, by column. The service leaves out volatilities that
// it could not work out.
type chain struct {
	Days       []int      `json:"dte"`
	Volatility []*float64 `json:"iv"`
}

func (c *Client) impliedOn(ctx context.Context, day domain.Date) (float64, error) {
	query := url.Values{
		"date":        {day.String()},
		"dte":         {fmt.Sprintf("%d-%d", volatility.FirstExpiry, volatility.LastExpiry)},
		"strikeLimit": {"2"}, // the nearest to the price, as registered
	}
	var got chain
	if err := c.get(ctx, "/options/chain/AAPL/?"+query.Encode(), &got); err != nil {
		return 0, err
	}
	expiries, err := got.expiries()
	if err != nil {
		return 0, err
	}
	yearly, ok := volatility.Implied(expiries)
	if !ok {
		return 0, errNothingNear
	}
	return yearly, nil
}

// expiries averages the contracts that end on the same day.
func (c chain) expiries() ([]volatility.Expiry, error) {
	if len(c.Days) != len(c.Volatility) {
		return nil, errors.New("the columns of the answer differ in length")
	}
	byDays := map[int][]float64{}
	var order []int
	for i, days := range c.Days {
		if c.Volatility[i] == nil || *c.Volatility[i] <= 0 {
			continue
		}
		if len(byDays[days]) == 0 {
			order = append(order, days)
		}
		byDays[days] = append(byDays[days], *c.Volatility[i])
	}
	slices.Sort(order)
	var out []volatility.Expiry
	for _, days := range order {
		sum := 0.0
		for _, v := range byDays[days] {
			sum += v
		}
		e, err := volatility.NewExpiry(days, sum/float64(len(byDays[days])))
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// get reads the answer to a request into a value.
func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if failed, ok := errors.AsType[*url.Error](err); ok {
		err = failed.Err // without the long address, which hides the reason
	}
	if err != nil {
		return fmt.Errorf("no answer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return err
	}
	var problem struct {
		S      string
		ErrMsg string
	}
	if err := json.Unmarshal(text, &problem); err != nil {
		return fmt.Errorf("the service gave an answer that makes no sense, with status %s", resp.Status)
	}
	switch problem.S {
	case "ok":
		return json.Unmarshal(text, into)
	case "no_data":
		return errNoDay
	default:
		return fmt.Errorf("the service answered: %s", problem.ErrMsg)
	}
}
