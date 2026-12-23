package company

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/stats"
)

// Assumptions of the fair-value models. None could be tested here, because that needs
// accounts of companies that later failed, which are not freely available.
const (
	marketPremium = 0.05 // expected yearly return of shares beyond bills
	fade          = 0.62 // share of unusual profit that lasts another year (Dechow and others, 1999)
	maxReturn     = 0.60 // on book value; above this, buybacks have shrunk book value too far to use
	minPEMonths   = 60
	maxPEMonths   = 120
)

// The fair-value models.
const (
	ResidualIncome = "residual income"
	PastMultiple   = "own past P/E"
)

// Estimate is what one model says a share is worth.
type Estimate struct {
	model string
	price domain.Price
}

// Model returns the name of the model.
func (e Estimate) Model() string { return e.model }

// Price returns the estimated worth of a share.
func (e Estimate) Price() domain.Price { return e.price }

// CostOfEquity returns the yearly return investors would ask for the company's market risk:
// what bills paid over the last year plus beta times the market premium.
func (s Snapshot) CostOfEquity(r Risk) (float64, error) {
	name := french.FactorSeries("us", "rf")
	last, _, ok := s.reader.Latest(name)
	bills, okWindow := s.reader.Window(name, last, 12)
	if !ok || !okWindow {
		return 0, fmt.Errorf("bill rates have not been downloaded")
	}
	if s.day.Month().Sub(last) > monthlyRanking {
		return 0, fmt.Errorf("the stored bill rates end in %s, too old to use", last)
	}
	return 12*stats.Mean(bills) + r.beta*marketPremium, nil
}

// FairValues returns what each model makes of the company, and why any could not be used.
func (s Snapshot) FairValues(r Risk) (estimates []Estimate, missing map[string]error) {
	missing = map[string]error{}
	for _, m := range []struct {
		name  string
		value func(Risk) (float64, error)
	}{{ResidualIncome, s.residualIncome}, {PastMultiple, s.pastMultiple}} {
		usd, err := m.value(r)
		if err != nil {
			missing[m.name] = err
			continue
		}
		p, err := domain.NewPrice(usd)
		if err != nil {
			missing[m.name] = errors.New("the model gives the shares no value")
			continue
		}
		estimates = append(estimates, Estimate{m.name, p})
	}
	return estimates, missing
}

// residualIncome values a share at its book value plus the profit beyond the cost of equity,
// which is assumed to fade away (Ohlson, 1995).
func (s Snapshot) residualIncome(r Risk) (float64, error) {
	before, okBefore := s.annual(sec.Equity, 1)
	income, okIncome := s.annual(sec.NetIncome, 0)
	if !okBefore || !okIncome {
		return 0, fmt.Errorf("two years of accounts are needed")
	}
	if before <= 0 || s.equity <= 0 {
		return 0, fmt.Errorf("the book value is negative")
	}
	if income/min(before, s.equity) > maxReturn {
		return 0, fmt.Errorf("profit is so large beside book value that book value no longer describes the company")
	}
	cost, err := s.CostOfEquity(r)
	if err != nil {
		return 0, err
	}
	unusual := income - cost*before
	return (s.equity + unusual*fade/(1+cost-fade)) / s.shares, nil
}

// pastMultiple values a share at the company's own middling price-to-earnings ratio of the
// past five to ten years.
func (s Snapshot) pastMultiple(Risk) (float64, error) {
	income, ok := s.annual(sec.NetIncome, 0)
	if !ok || income <= 0 {
		return 0, fmt.Errorf("the company made no profit last year")
	}
	multiples, err := s.pastMultiples()
	if err != nil {
		return 0, err
	}
	if len(multiples) < minPEMonths {
		return 0, fmt.Errorf("%d months with a price and a profit are needed, there are %d", minPEMonths, len(multiples))
	}
	return stats.Quantile(multiples, 0.5) * income / s.shares, nil
}

// pastMultiples returns the price-to-earnings ratio at each month end, oldest first, on the
// profit that had been filed by then. It stops at the latest gap.
func (s Snapshot) pastMultiples() ([]float64, error) {
	var out []float64
	last := s.day.LastFullMonth()
	adjustment, err := s.splitAdjustments()
	if err != nil {
		return nil, err
	}
	for m := last; last.Sub(m) < maxPEMonths; m = m.Add(-1) {
		price, ok := s.monthly[m]
		income, shares, okFiled := s.filedBy(m, adjustment)
		if !ok || !okFiled || income <= 0 {
			break
		}
		out = append(out, price*shares/income)
	}
	slices.Reverse(out)
	return out, nil
}

// filedBy returns the yearly profit and the share count, in today's shares, that were
// public at the end of month m.
func (s Snapshot) filedBy(m domain.Month, adjustment map[domain.Month]float64) (income, shares float64, ok bool) {
	then := s.reader.Earlier(m.End())
	year, income, okIncome := then.Latest(sec.SeriesName(s.cik, sec.NetIncome))
	counted, shares, okShares := then.Latest(sec.SeriesName(s.cik, sec.Shares))
	if !okIncome || !okShares || m.Sub(year) > maxAccountMonths || m.Sub(counted) > maxShareMonths {
		return 0, 0, false
	}
	return income, shares * adjustment[counted], true
}

// splitAdjustments returns the number of today's shares that one share of each month has
// become. Prices are already restated for splits, but share counts are as filed. It fails
// when a jump in the count may be shares issued to buy another company.
func (s Snapshot) splitAdjustments() (map[domain.Month]float64, error) {
	name := sec.SeriesName(s.cik, sec.Shares)
	out := map[domain.Month]float64{}
	factor, later := 1.0, s.shares
	newest, _, _ := s.reader.Latest(name)
	for m := newest; newest.Sub(m) < maxPEMonths+maxShareMonths; m = m.Add(-1) {
		count, ok := s.reader.At(name, m)
		if !ok {
			continue
		}
		ratio := splitRatio(later / count)
		if ratio != 1 && !s.equitySteady(m) {
			return nil, fmt.Errorf("the share count jumped after %s, and it is unclear whether shares were split or issued", m)
		}
		factor *= ratio
		out[m] = factor
		later = count
	}
	return out, nil
}

// equitySteady reports whether book value changed little between the business years around
// month m. A split leaves it as it was; shares issued to buy a company add to it.
func (s Snapshot) equitySteady(m domain.Month) bool {
	const most = 1.4
	name := sec.SeriesName(s.cik, sec.Equity)
	find := func(from domain.Month, step int) (float64, bool) {
		for i := range 12 {
			if x, ok := s.reader.At(name, from.Add(i*step)); ok {
				return x, true
			}
		}
		return 0, false
	}
	before, okBefore := find(m, -1)
	after, okAfter := find(m.Add(1), 1)
	if !okAfter {
		return true // the jump is after the last business year; only a count filed since shows it
	}
	return okBefore && before > 0 && after/before < most
}

// splitRatio recognises a split in the change of a share count: about a whole number of
// new shares for one old, three for two, or the reverse. Other changes give 1.
func splitRatio(change float64) float64 {
	const tolerance = 0.06
	if change < 1 {
		return 1 / splitRatioUp(1/change, tolerance)
	}
	return splitRatioUp(change, tolerance)
}

func splitRatioUp(change, tolerance float64) float64 {
	ratio := math.Round(change)
	if math.Abs(change-1.5) < tolerance*1.5 {
		ratio = 1.5
	}
	if ratio > 1 && math.Abs(change/ratio-1) < tolerance {
		return ratio
	}
	return 1
}

// TimeToFairValue returns how many months the price-to-earnings ratio has taken to close
// half of a gap to its average. It reports false when the ratio cannot be told from one
// that wanders without returning, which is the usual case.
func (s Snapshot) TimeToFairValue() (months float64, ok bool) {
	multiples, err := s.pastMultiples()
	if err != nil {
		return 0, false
	}
	for i, x := range multiples {
		multiples[i] = math.Log(x)
	}
	r, err := stats.MeasureReversion(multiples)
	if err != nil {
		return 0, false
	}
	return r.HalfLife()
}

// Agreement says how close the estimates are to each other: 1 when equal, 0 when the
// highest is at least twice the lowest. With fewer than two there is nothing to compare.
func Agreement(estimates []Estimate) (float64, bool) {
	if len(estimates) < 2 {
		return 0, false
	}
	lowest, highest := math.Inf(1), 0.0
	for _, e := range estimates {
		lowest, highest = min(lowest, e.price.USD()), max(highest, e.price.USD())
	}
	return max(0, 1-math.Log2(highest/lowest)), true
}
