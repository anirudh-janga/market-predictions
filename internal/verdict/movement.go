package verdict

import (
	"math"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/volatility"
)

// minDays is how many daily returns a month needs, as in the study of volatility.
const minDays = 15

// Settle returns what the methods behind a forecast expected beside how much the price then
// moved. It reports false until the forecast is judged, and if there were no estimates or too few
// prices. The prices are those that On takes.
func Settle(f domain.Forecast, prices []domain.Quote, today domain.Date) (volatility.Settled, bool) {
	if len(f.Estimates()) == 0 || On(f, prices, today).State() != Judged {
		return volatility.Settled{}, false
	}
	var returns []float64
	for i := 1; i < len(prices); i++ {
		if prices[i].Day().After(f.Quote().Day()) && !prices[i].Day().After(f.Due()) {
			returns = append(returns, math.Log(prices[i].Price().USD()/prices[i-1].Price().USD()))
		}
	}
	if len(returns) < minDays*f.Horizon().Months() {
		return volatility.Settled{}, false
	}
	variance := volatility.OfDays(returns)
	if !(variance > 0) {
		return volatility.Settled{}, false
	}
	return volatility.Settled{
		Ticker: f.Ticker(), Made: f.Made().Month(), Estimates: f.Estimates(), Actual: volatility.Yearly(variance),
	}, true
}
