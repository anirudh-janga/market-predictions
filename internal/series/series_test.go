package series_test

import (
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// Users' databases hold these names.
func TestNamesNeverChange(t *testing.T) {
	cik, err := domain.ParseCIK("320193")
	if err != nil {
		t.Fatal(err)
	}
	for got, want := range map[timeline.Name]timeline.Name{
		series.MarketExcess:                    "us/factor/mkt-rf",
		series.Bills:                           "us/factor/rf",
		series.StockPrice:                      "shiller/price",
		series.Dividend:                        "shiller/dividend",
		series.Earnings:                        "shiller/earnings",
		series.CPI:                             "shiller/cpi",
		series.Decile(premium.Value, 10):       "us/value/decile-10",
		series.Breakpoint(premium.Momentum, 5): "us/momentum/breakpoint-5",
		series.Factor("asia-pacific", "hml"):   "asia-pacific/factor/hml",
		series.Account(cik, series.Equity):     "company/0000320193/equity",
		series.Account(cik, series.Assets):     "company/0000320193/assets",
		series.Account(cik, series.NetIncome):  "company/0000320193/net-income",
		series.Account(cik, series.Interest):   "company/0000320193/interest",
		series.Account(cik, series.Operating):  "company/0000320193/operating-income",
		series.Account(cik, series.Shares):     "company/0000320193/shares",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
