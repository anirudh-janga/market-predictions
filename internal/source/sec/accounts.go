package sec

import (
	"context"
	"fmt"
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
	Revenue   Item = "revenue"
	Interest  Item = "interest"
	Operating Item = "operating-income"
	Shares    Item = "shares" // outstanding, from annual and quarterly reports
)

// SeriesName names an item of a company in the store.
func SeriesName(c domain.CIK, i Item) string { return fmt.Sprintf("company/%s/%s", c, i) }

// line says where an item is found. Companies use different tags, and change them, so
// each month takes the first tag that has it.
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
		usd(Revenue, true, "RevenueFromContractWithCustomerExcludingAssessedTax", "Revenues", "SalesRevenueNet",
			"RevenueFromContractWithCustomerIncludingAssessedTax"),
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

// Accounts returns every item as a series of observations. Each figure is the one first
// filed, public from the day it was filed: later restatements are ignored, because nobody
// could have acted on them.
func (c *Client) Accounts(ctx context.Context, cik domain.CIK) (map[Item][]timeline.Observation, error) {
	var body struct{ Facts taxonomies }
	if err := c.get(ctx, fmt.Sprintf("%s/api/xbrl/companyfacts/CIK%s.json", c.dataURL, cik), &body); err != nil {
		return nil, fmt.Errorf("accounts of %s: %w", cik, err)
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

// shares prefers the count on the cover of each report. Companies with several classes of
// shares often leave it out, and then the average count behind earnings per share is used.
func (t taxonomies) shares() ([]timeline.Observation, error) {
	anyReport := func(fact, bool) bool { return true }
	cover, err := t.collect(line{Shares, "dei", "shares", false, []string{"EntityCommonStockSharesOutstanding"}}, anyReport)
	if err != nil || len(cover) > 0 {
		return cover, err
	}
	return t.collect(line{Shares, "us-gaap", "shares", true,
		[]string{"WeightedAverageNumberOfDilutedSharesOutstanding"}}, anyReport)
}

func (t taxonomies) collect(l line, wanted func(fact, bool) bool) ([]timeline.Observation, error) {
	byMonth := map[domain.Month]timeline.Observation{}
	for _, tag := range l.tags {
		found := map[domain.Month]timeline.Observation{}
		for _, f := range t[l.taxonomy][tag].Units[l.unit] {
			if !wanted(f, l.duration) {
				continue
			}
			o, err := f.observe()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", tag, err)
			}
			if old, exists := found[o.Month()]; !exists || o.Public().Before(old.Public()) {
				found[o.Month()] = o
			}
		}
		for m, o := range found {
			if _, exists := byMonth[m]; !exists {
				byMonth[m] = o
			}
		}
	}
	out := make([]timeline.Observation, 0, len(byMonth))
	for _, o := range byMonth {
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b timeline.Observation) int { return a.Month().Sub(b.Month()) })
	return out, nil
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
