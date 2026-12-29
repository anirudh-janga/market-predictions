package options

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// Past is what the studies need of a share, by month.
type Past struct {
	Variance []timeline.Observation // mean squared daily log return
	Implied  []timeline.Observation // yearly volatility implied at the end of the month
}

// The service has Apple's prices from firstPrices or earlier. Before firstImplied it gives
// option prices without volatilities.
var (
	firstPrices  = domain.MonthOf(2005, time.January)
	firstImplied = domain.MonthOf(2010, time.July)
)

// Apple returns the past of the one share that the service shows without an account, up to a
// month that is over.
func (c *Client) Apple(ctx context.Context, last domain.Month) (Past, error) {
	var out Past
	var err error
	if out.Variance, err = c.variances(ctx, firstPrices, last); err != nil {
		return Past{}, fmt.Errorf("prices of Apple from Market Data: %w", err)
	}
	for m := firstImplied; m.Sub(last) <= 0; m = m.Add(1) {
		yearly, err := c.implied(ctx, m.End())
		if errors.Is(err, errNothingNear) {
			continue
		}
		if err != nil {
			return Past{}, fmt.Errorf("options on Apple from Market Data in %s: %w", m, err)
		}
		o, err := timeline.Observe(m, yearly, m.End())
		if err != nil {
			return Past{}, err
		}
		out.Implied = append(out.Implied, o)
	}
	return out, nil
}

// minDays is the least number of days with a return for a month to count, as registered.
const minDays = 15

// variances sums up daily closes, which the service adjusts for splits, by month.
func (c *Client) variances(ctx context.Context, first, last domain.Month) ([]timeline.Observation, error) {
	var days struct {
		T []int64
		C []float64
	}
	query := url.Values{"from": {first.Add(-1).End().String()}, "to": {last.End().AddDays(1).String()}}
	if err := c.get(ctx, "/stocks/candles/D/AAPL/?"+query.Encode(), &days); err != nil {
		return nil, err
	}
	if len(days.T) != len(days.C) {
		return nil, errors.New("the columns of the answer differ in length")
	}
	returns := map[domain.Month][]float64{}
	for i := 1; i < len(days.T); i++ {
		m := domain.DateOf(time.Unix(days.T[i], 0).UTC()).Month()
		returns[m] = append(returns[m], math.Log(days.C[i]/days.C[i-1]))
	}
	var out []timeline.Observation
	for m := first; m.Sub(last) <= 0; m = m.Add(1) {
		if len(returns[m]) < minDays {
			continue
		}
		o, err := timeline.Observe(m, volatility.OfDays(returns[m]), m.End())
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}
