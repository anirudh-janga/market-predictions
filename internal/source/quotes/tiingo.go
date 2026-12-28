package quotes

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
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
)

// DefaultTiingoURL is the address of the service described at
// https://www.tiingo.com/documentation/end-of-day.
const DefaultTiingoURL = "https://api.tiingo.com"

const maxResponse = 16 << 20

const howToGetToken = "Share prices come from Tiingo, which needs a free account. Sign up at https://www.tiingo.com, " +
	"then copy your token from https://www.tiingo.com/account/api/token"

// Keeper keeps the user's token between runs. Load returns an empty text if there is none.
type Keeper interface {
	Load() (string, error)
	Save(token string) error
}

// Tiingo reads prices from tiingo.com with the token of the user's account.
type Tiingo struct {
	http  *http.Client
	url   string
	token Keeper
}

// NewTiingo returns a client of the service at url.
func NewTiingo(h *http.Client, url string, token Keeper) *Tiingo {
	return &Tiingo{h, strings.TrimSuffix(url, "/"), token}
}

// Needs says what the user must do before prices can be fetched, or nothing if that is done.
func (s *Tiingo) Needs() string {
	if token, err := s.token.Load(); err == nil && token == "" {
		return howToGetToken
	}
	return "" // a file that cannot be read is reported when prices are fetched
}

// Authorize keeps a token for later, if the service accepts it.
func (s *Tiingo) Authorize(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return errors.New("the token is empty")
	}
	var company struct{ Ticker string }
	if err := s.get(ctx, token, "/tiingo/daily/AAPL", &company); err != nil {
		return fmt.Errorf("check the token with Tiingo: %w", err)
	}
	return s.token.Save(token)
}

// Fetch returns the closing prices of a share from first to last, adjusted for splits.
func (s *Tiingo) Fetch(ctx context.Context, t domain.Ticker, first, last domain.Date) ([]domain.Quote, error) {
	out, err := s.fetch(ctx, t, first, last)
	if err != nil {
		return nil, fmt.Errorf("prices of %s from Tiingo: %w", t, err)
	}
	return out, nil
}

func (s *Tiingo) fetch(ctx context.Context, t domain.Ticker, first, last domain.Date) ([]domain.Quote, error) {
	token, err := s.token.Load()
	if err != nil {
		return nil, err
	}
	if token == "" {
		return nil, errors.New("no token yet")
	}
	var days []day
	query := url.Values{"startDate": {first.String()}, "endDate": {last.String()}}
	if err := s.get(ctx, token, "/tiingo/daily/"+url.PathEscape(t.String())+"/prices?"+query.Encode(), &days); err != nil {
		return nil, err
	}
	if len(days) == 0 {
		return nil, errors.New("no prices for this symbol")
	}
	return adjusted(days)
}

// day is one day of trading. The close is as traded. The service also has an adjusted one,
// but that takes out dividends too, which would understate past prices.
type day struct {
	Date        time.Time
	Close       float64
	SplitFactor float64 // new shares for each old one, on the first day that they trade
}

// adjusted restates closes in today's shares, by the splits that came after each.
func adjusted(days []day) ([]domain.Quote, error) {
	slices.SortFunc(days, func(a, b day) int { return b.Date.Compare(a.Date) }) // newest first
	shares := 1.0
	out := make([]domain.Quote, len(days))
	for i, d := range days {
		price, err := domain.NewPrice(d.Close / shares)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", domain.DateOf(d.Date), err)
		}
		if d.SplitFactor <= 0 {
			return nil, fmt.Errorf("%s: split factor %g is not positive", domain.DateOf(d.Date), d.SplitFactor)
		}
		out[len(days)-1-i] = domain.NewQuote(domain.DateOf(d.Date), price)
		shares *= d.SplitFactor
	}
	return out, nil
}

// get reads the answer to a request into a value.
func (s *Tiingo) get(ctx context.Context, token, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Token "+token) // not in the address, which errors show
	resp, err := s.http.Do(req)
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
	if resp.StatusCode == http.StatusOK && json.Unmarshal(text, into) == nil {
		return nil
	}
	var problem struct{ Detail string }
	if json.Unmarshal(text, &problem) == nil && problem.Detail != "" {
		return fmt.Errorf("the service answered: %s", problem.Detail)
	}
	return fmt.Errorf("the service gave an answer that makes no sense, with status %s", resp.Status)
}
