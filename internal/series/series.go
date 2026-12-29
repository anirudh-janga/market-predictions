// Package series names every monthly series kept in the store. Sources write under these
// names and everything else reads by them, so neither has to know the other. The names are
// in users' databases: changing the text of one would lose its data.
package series

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Returns of the US stock market.
const (
	MarketExcess timeline.Name = "us/factor/mkt-rf" // beyond treasury bills
	Bills        timeline.Name = "us/factor/rf"
)

// The long history of US stocks, from Shiller.
const (
	StockPrice timeline.Name = "shiller/price"    // average of daily closes in the month
	Dividend   timeline.Name = "shiller/dividend" // per share, annual rate
	Earnings   timeline.Name = "shiller/earnings" // per share, trailing year
	CPI        timeline.Name = "shiller/cpi"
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

// DailyVariance names the mean squared daily log return of an asset in each month.
func DailyVariance(asset string) timeline.Name {
	return timeline.Name("us/daily-variance/" + asset)
}

// DailyGrowth names the total log return of an asset in each month.
func DailyGrowth(asset string) timeline.Name {
	return timeline.Name("us/daily-growth/" + asset)
}

// Regions lists the markets outside the US with factor data.
func Regions() []string { return []string{"europe", "japan", "asia-pacific", "emerging"} }

// Decile names the monthly return of decile d of a sort, from 1 (lowest) to 10 (highest).
func Decile(p premium.Premium, d int) timeline.Name {
	return timeline.Name(fmt.Sprintf("us/%s/decile-%d", p, d))
}

// Breakpoint names the value below which the given percentage of NYSE companies fall.
// Percentages run from 5 to 95 in steps of 5.
func Breakpoint(p premium.Premium, percent int) timeline.Name {
	return timeline.Name(fmt.Sprintf("us/%s/breakpoint-%d", p, percent))
}

// Factor names the monthly return of a factor in a market: "us" or a region. The factors
// are mkt-rf, smb, hml, rmw, cma, wml and rf.
func Factor(market, factor string) timeline.Name {
	return timeline.Name(market + "/factor/" + factor)
}

// Item is a line of a company's accounts.
type Item string

// The items kept. All but Shares are from annual accounts, in dollars.
const (
	Equity    Item = "equity"
	Assets    Item = "assets"
	NetIncome Item = "net-income"
	Interest  Item = "interest"
	Operating Item = "operating-income"
	Shares    Item = "shares" // outstanding, from annual and quarterly reports
)

// Items lists every item kept.
func Items() []Item { return []Item{Equity, Assets, NetIncome, Interest, Operating, Shares} }

// Account names an item of a company's accounts.
func Account(c domain.CIK, i Item) timeline.Name {
	return timeline.Name(fmt.Sprintf("company/%s/%s", c, i))
}
