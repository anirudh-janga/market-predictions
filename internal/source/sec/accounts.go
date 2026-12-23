package sec

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Item is a line of the accounts.
type Item string

// The items read. All but Shares are from annual accounts, in dollars.
const (
	Equity    Item = "equity"
	Assets    Item = "assets"
	NetIncome Item = "net-income"
	Interest  Item = "interest"
	Operating Item = "operating-income"
	Shares    Item = "shares" // outstanding, from annual and quarterly reports
)

// Items lists every item read.
func Items() []Item { return []Item{Equity, Assets, NetIncome, Interest, Operating, Shares} }

// SeriesName names an item of a company in the store.
func SeriesName(c domain.CIK, i Item) string { return fmt.Sprintf("company/%s/%s", c, i) }

// line says where an item is found. Companies use different tags, and change them, so
// each month takes whichever was filed first, and among those the first tag in the list.
type line struct {
	item     Item
	taxonomy string
	unit     string
	duration bool // over a year, rather than at one date
	tags     []string
}

func lines() []line {
	usd := func(i Item, duration bool, tags ...string) line { return line{i, "us-gaap", "USD", duration, tags} }
	return []line{
		usd(Equity, false, "StockholdersEquity", "StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest"),
		usd(Assets, false, "Assets"),
		usd(NetIncome, true, "NetIncomeLoss", "ProfitLoss"),
		usd(Interest, true, "InterestExpense", "InterestExpenseNonoperating"),
		usd(Operating, true, "OperatingIncomeLoss"),
	}
}

// fact is one figure in one filing.
type fact struct {
	Start, End, Form, Filed string
	Val                     float64
}

type taxonomies map[string]map[string]struct {
	Units map[string][]fact
}

// ErrForeignRules means the company does not report under US accounting rules, which are
// the only ones this package reads.
var ErrForeignRules = errors.New("the company does not report under US accounting rules")

// Accounts returns every item as a series of observations. Each figure is the one first
// filed, public from the day it was filed: later restatements are ignored, because nobody
// could have acted on them.
func (c *Client) Accounts(ctx context.Context, cik domain.CIK) (map[Item][]timeline.Observation, error) {
	var body struct{ Facts taxonomies }
	if err := c.get(ctx, fmt.Sprintf("%s/api/xbrl/companyfacts/CIK%s.json", c.dataURL, cik), &body); err != nil {
		return nil, fmt.Errorf("accounts of %s: %w", cik, err)
	}
	if len(body.Facts["us-gaap"]) == 0 {
		return nil, fmt.Errorf("accounts of %s: %w", cik, ErrForeignRules)
	}
	out := map[Item][]timeline.Observation{}
	for _, l := range lines() {
		obs, err := body.Facts.collect(l, fact.annual)
		if err != nil {
			return nil, fmt.Errorf("accounts of %s: %s: %w", cik, l.item, err)
		}
		out[l.item] = obs
	}
	var err error
	if out[Shares], err = body.Facts.shares(); err != nil {
		return nil, fmt.Errorf("accounts of %s: shares: %w", cik, err)
	}
	return out, nil
}

// maxCoverGap is how many months may pass after the last count on a cover before the
// average count takes over. Counts normally come every three months.
const maxCoverGap = 12

// shares prefers the count on the cover of each report. Companies that add a second class
// of shares often stop giving it; from then on the average count behind earnings per share
// is used.
func (t taxonomies) shares() ([]timeline.Observation, error) {
	some := func(f fact, _ bool) bool { return f.Val > 0 } // some covers say 0 by mistake
	out, err := t.collect(line{Shares, "dei", "shares", false, []string{"EntityCommonStockSharesOutstanding"}}, some)
	if err != nil {
		return nil, err
	}
	average, err := t.collect(line{Shares, "us-gaap", "shares", true,
		[]string{"WeightedAverageNumberOfDilutedSharesOutstanding"}}, some)
	if err != nil || len(out) == 0 {
		return average, err
	}
	last := out[len(out)-1].Month()
	for _, o := range average {
		if o.Month().Sub(last) > maxCoverGap {
			out = append(out, o)
		}
	}
	return out, nil
}

func (t taxonomies) collect(l line, wanted func(fact, bool) bool) ([]timeline.Observation, error) {
	first := map[domain.Month]timeline.Observation{}
	for _, tag := range l.tags {
		for _, f := range t[l.taxonomy][tag].Units[l.unit] {
			if !wanted(f, l.duration) {
				continue
			}
			o, err := f.observe()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", tag, err)
			}
			if old, exists := first[o.Month()]; !exists || o.Public().Before(old.Public()) {
				first[o.Month()] = o
			}
		}
	}
	return slices.SortedFunc(maps.Values(first), func(a, b timeline.Observation) int {
		return a.Month().Sub(b.Month())
	}), nil
}

// annual reports whether the figure comes from annual accounts and, for a flow, covers
// about a year. Annual reports also contain quarters.
func (f fact) annual(duration bool) bool {
	if f.Form != "10-K" && f.Form != "20-F" && f.Form != "40-F" {
		return false
	}
	if !duration {
		return true
	}
	start, errStart := domain.ParseDate(f.Start)
	end, errEnd := domain.ParseDate(f.End)
	days := end.DaysSince(start)
	return errStart == nil && errEnd == nil && days > 340 && days < 390
}

// observe dates the figure to the month in which its period ended. Some companies end
// their year in the first days of a month, or file before the month is over; the figure
// then counts as public from the end of the month.
func (f fact) observe() (timeline.Observation, error) {
	end, err := domain.ParseDate(f.End)
	if err != nil {
		return timeline.Observation{}, err
	}
	filed, err := domain.ParseDate(f.Filed)
	if err != nil {
		return timeline.Observation{}, err
	}
	month := end.Month()
	if filed.Before(month.End()) {
		filed = month.End()
	}
	return timeline.Observe(month, f.Val, filed)
}
