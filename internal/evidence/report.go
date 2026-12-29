package evidence

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/premium"
)

// Report holds everything the studies found. It and the types below are plain records,
// written once by the runner and saved as JSON; judgements about them are methods.
type Report struct {
	DataThrough string     `json:"data_through"` // last month of the US data
	Findings    []Finding  `json:"findings"`
	Nonlinear   *Nonlinear `json:"nonlinear_structure,omitempty"` // nil until tested
	Ranges      []Range    `json:"ranges,omitempty"`
	Fits        []Fit      `json:"fits,omitempty"`
}

// Finding is the evidence for one model at one horizon.
type Finding struct {
	Study       string       `json:"study"`
	Model       string       `json:"model"`
	Months      int          `json:"horizon_months"`
	Development Development  `json:"development"`
	Holdout     *Holdout     `json:"holdout,omitempty"`
	Replication *Replication `json:"replication,omitempty"`
	Economics   *Economics   `json:"economics,omitempty"`
}

// Development holds results on outcomes that ended by the development cut-off.
type Development struct {
	Months             int      `json:"months"`
	Blocks             int      `json:"separate_outcomes"`
	RSquared           float64  `json:"out_of_sample_r2"`
	PValue             float64  `json:"p_value"`
	HolmPValue         float64  `json:"holm_p_value"`
	IntervalFactor     float64  `json:"interval_factor"`
	BeatRate           float64  `json:"beat_rate"`
	OverfitProbability *float64 `json:"overfit_probability,omitempty"`
}

// Holdout holds results on forecasts made after the development cut-off.
type Holdout struct {
	Months         int     `json:"months"`
	Blocks         int     `json:"separate_outcomes"`
	RSquared       float64 `json:"out_of_sample_r2"`
	PValue         float64 `json:"p_value"`
	Coverage       float64 `json:"coverage_of_80pc_interval"`
	Brier          float64 `json:"brier"`
	BrierReference float64 `json:"brier_reference"`
}

// Replication is the same premium measured outside the US.
type Replication struct {
	Months     int     `json:"months"`
	AnnualMean float64 `json:"annual_mean"`
	PValue     float64 `json:"p_value"`
}

// Economics is what holding the favoured deciles would have earned beyond the market in
// the holdout, after assumed costs.
type Economics struct {
	Months         int     `json:"months"`
	AnnualCost     float64 `json:"annual_cost"`
	AnnualExcess   float64 `json:"annual_net_excess"`
	SharpeRatio    float64 `json:"annual_sharpe_ratio"`
	DeflatedSharpe float64 `json:"deflated_sharpe"`
}

// Nonlinear is the surrogate-data test for structure beyond linear correlation.
type Nonlinear struct {
	Months          int        `json:"months"`
	PredictionError float64    `json:"prediction_error"`
	SurrogateError  float64    `json:"median_surrogate_error"`
	PValue          float64    `json:"p_value"`
	Lyapunov        float64    `json:"lyapunov_exponent"`
	SurrogateRange  [2]float64 `json:"surrogate_lyapunov_95pc_range"`
}

// Detected reports whether structure beyond linear correlation was found. It is not
// evidence of chaos: changing volatility can produce it too.
func (n Nonlinear) Detected() bool { return n.PValue < 0.05 }

// HoldoutRun reports whether any holdout has been scored.
func (r Report) HoldoutRun() bool {
	return slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Holdout != nil })
}

// Find returns the finding for a model at a horizon.
func (r Report) Find(model string, h domain.Horizon) (Finding, bool) {
	for _, f := range r.Findings {
		if f.Model == model && f.Months == h.Months() {
			return f, true
		}
	}
	return Finding{}, false
}

// GradeOf returns the grade of a premium at a horizon. One that was never tested there is
// untested.
func (r Report) GradeOf(p premium.Premium, h domain.Horizon) Grade {
	f, _ := r.Find(p.Model(), h)
	return f.Grade()
}

// Volatility returns the supported model of volatility to use at a horizon: the one that did
// best in development. It reports false if there is none.
func (r Report) Volatility(h domain.Horizon) (Fit, bool) {
	var best Fit
	highest := 0.0
	for _, fit := range r.Fits {
		if fit.Months != h.Months() {
			continue
		}
		f, ok := r.Find(fit.Model, h)
		if ok && f.Grade().Weight() > 0 && f.Development.RSquared > highest {
			best, highest = fit, f.Development.RSquared
		}
	}
	return best, highest > 0
}

// Supports reports whether evidence supports a premium at any of the horizons.
func (r Report) Supports(p premium.Premium, horizons ...domain.Horizon) bool {
	return slices.ContainsFunc(horizons, func(h domain.Horizon) bool { return r.GradeOf(p, h).Weight() > 0 })
}

// Write saves the report as JSON.
func (r Report) Write(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return fmt.Errorf("write evidence report: %w", err)
	}
	return nil
}

// Read loads a report written by Write.
func Read(r io.Reader) (Report, error) {
	var out Report
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return Report{}, fmt.Errorf("read evidence report: %w", err)
	}
	return out, nil
}
