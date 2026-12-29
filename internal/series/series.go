// Package series names every monthly series kept in the store. Sources write under these
// names and everything else reads by them, so neither has to know the other. The names are
// in users' databases: changing the text of one would lose its data.
package series

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Returns of the US stock market.
const (
	MarketExcess timeline.Name = "us/factor/mkt-rf" // beyond treasury bills
	Bills        timeline.Name = "us/factor/rf"
)

// DailyMarket is the US market among the DailyAssets.
const DailyMarket = "market"

// DailyAssets lists the market and the industries whose daily returns are summed up by month.
func DailyAssets() []string {
	return []string{
		DailyMarket,
		"agric", "food", "soda", "beer", "smoke", "toys", "fun", "books", "hshld", "clths",
		"hlth", "medeq", "drugs", "chems", "rubbr", "txtls", "bldmt", "cnstr", "steel", "fabpr",
		"mach", "elceq", "autos", "aero", "ships", "guns", "gold", "mines", "coal", "oil",
		"util", "telcm", "persv", "bussv", "hardw", "softw", "chips", "labeq", "paper", "boxes",
		"trans", "whlsl", "rtail", "meals", "banks", "insur", "rlest", "fin", "other",
	}
}

// Apple is not among the DailyAssets. It is the one company on which options were tested.
const Apple = "apple"

// ImpliedVolatility names the yearly volatility that options on an asset imply at the end of
// each month.
func ImpliedVolatility(asset string) timeline.Name {
	return timeline.Name("us/implied-volatility/" + asset)
}

// DailyVariance names the mean squared daily log return of an asset in each month.
func DailyVariance(asset string) timeline.Name {
	return timeline.Name("us/daily-variance/" + asset)
}

// DailyGrowth names the total log return of an asset in each month.
func DailyGrowth(asset string) timeline.Name {
	return timeline.Name("us/daily-growth/" + asset)
}

// Factor names the monthly return of a US factor: mkt-rf, smb, hml or rf.
func Factor(factor string) timeline.Name { return timeline.Name("us/factor/" + factor) }

// Item is a line of a company's accounts.
type Item string

// The items kept. All but Shares are from annual accounts, in dollars.
const (
	Equity    Item = "equity"
	NetIncome Item = "net-income"
	Shares    Item = "shares" // outstanding, from annual and quarterly reports
)

// Items lists every item kept.
func Items() []Item { return []Item{Equity, NetIncome, Shares} }

// Account names an item of a company's accounts.
func Account(c domain.CIK, i Item) timeline.Name {
	return timeline.Name(fmt.Sprintf("company/%s/%s", c, i))
}
