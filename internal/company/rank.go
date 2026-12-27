package company

import (
	"fmt"

	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
)

// Rank is where a company stands among NYSE companies on one characteristic.
type Rank struct {
	of     characteristic
	value  float64
	decile int
}

// Premium returns the premium that the characteristic is claimed to earn.
func (r Rank) Premium() premium.Premium { return r.of.premium }

// String puts the rank into words.
func (r Rank) String() string {
	return fmt.Sprintf(r.of.words+"; tenth %d of 10 among US companies", r.value, r.decile)
}

// Value returns the characteristic itself: a ratio for value, percent for the others.
func (r Rank) Value() float64 { return r.value }

// Decile returns the tenth of companies it falls in, from 1, the lowest, to 10.
func (r Rank) Decile() int { return r.decile }

// Score returns the rank from -1 to +1, where +1 is the end that the studied claim expects
// to do best.
func (r Rank) Score() float64 { return r.of.premium.Score(r.decile) }

// characteristic measures a company in the units of the published breakpoints. The
// definitions follow Fama and French as closely as public accounts allow.
type characteristic struct {
	premium   premium.Premium
	maxMonths int // how old the ranking of all companies may be
	measure   func(Snapshot) (float64, error)
	words     string // with a place for the measure
}

// The library ranks momentum every month and the other characteristics every June, and
// publishes a month or two later.
const (
	monthlyRanking = 4
	yearlyRanking  = 15
)

func characteristics() []characteristic {
	return []characteristic{
		{premium.Value, yearlyRanking, Snapshot.bookToMarket, "book value is %.2f times the market value"},
		{premium.Profitability, yearlyRanking, Snapshot.operatingProfitability, "operating profit is %.0f%% of book value"},
		{premium.Investment, yearlyRanking, Snapshot.assetGrowth, "total assets changed by %.0f%% in a year"},
		{premium.Momentum, monthlyRanking, Snapshot.momentum, "the price changed by %.0f%% in the year to last month"},
	}
}

// Ranks places the company on each characteristic. It also returns, by name, why any
// could not be measured.
func (s Snapshot) Ranks() (ranks []Rank, missing map[string]error) {
	missing = map[string]error{}
	for _, c := range characteristics() {
		r, err := s.rank(c)
		if err != nil {
			missing[c.premium.String()] = err
			continue
		}
		ranks = append(ranks, r)
	}
	return ranks, missing
}

func (s Snapshot) rank(c characteristic) (Rank, error) {
	x, err := c.measure(s)
	if err != nil {
		return Rank{}, err
	}
	month, _, ok := s.reader.Latest(series.Breakpoint(c.premium, 10))
	if !ok {
		return Rank{}, fmt.Errorf("the ranking of US companies has not been downloaded")
	}
	if s.day.Month().Sub(month) > c.maxMonths {
		return Rank{}, fmt.Errorf("the stored ranking of US companies is from %s, too old to use", month)
	}
	decile := 1
	for percent := 10; percent <= 90; percent += 10 {
		limit, ok := s.reader.At(series.Breakpoint(c.premium, percent), month)
		if !ok {
			return Rank{}, fmt.Errorf("the ranking of US companies for %s is incomplete", month)
		}
		if x > limit {
			decile++
		}
	}
	return Rank{c, x, decile}, nil
}

func (s Snapshot) bookToMarket() (float64, error) {
	if s.equity <= 0 {
		return 0, fmt.Errorf("the book value is negative")
	}
	return s.equity / s.MarketValue(), nil
}

// operatingProfitability is operating income less interest, as a percentage of book value.
// A company that reports no interest expense is taken to have none worth reporting.
func (s Snapshot) operatingProfitability() (float64, error) {
	if s.equity <= 0 {
		return 0, fmt.Errorf("the book value is negative")
	}
	operating, ok := s.annual(series.Operating, 0)
	if !ok {
		return 0, fmt.Errorf("the company does not report operating income")
	}
	interest, _ := s.annual(series.Interest, 0)
	return 100 * (operating - interest) / s.equity, nil
}

func (s Snapshot) assetGrowth() (float64, error) {
	now, okNow := s.annual(series.Assets, 0)
	before, okBefore := s.annual(series.Assets, 1)
	if !okNow || !okBefore || before <= 0 {
		return 0, fmt.Errorf("two years of total assets are needed")
	}
	return 100 * (now/before - 1), nil
}

// momentum is the price change in percent over the year that ended one month ago.
func (s Snapshot) momentum() (float64, error) {
	last := s.day.LastFullMonth()
	now, okNow := s.monthly[last.Add(-1)]
	before, okBefore := s.monthly[last.Add(-12)]
	if !okNow || !okBefore {
		return 0, fmt.Errorf("a year of prices is needed")
	}
	return 100 * (now/before - 1), nil
}
