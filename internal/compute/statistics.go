package compute

import "context"

// RegressionInput is an outcome, a list for each predictor, and the lags up to which errors
// may be correlated.
type RegressionInput struct {
	Outcome    []float64   `json:"outcome"`
	Predictors [][]float64 `json:"predictors"`
	Lags       int         `json:"lags"`
}

// Regression has the intercept first in each list. The p-values are two-sided.
type Regression struct {
	Coefficients   []float64 `json:"coefficients"`
	StandardErrors []float64 `json:"standard_errors"`
	PValues        []float64 `json:"p_values"`
	RSquared       float64   `json:"r_squared"`
}

// Regression fits a line by least squares, with Newey-West standard errors.
func (c *Client) Regression(ctx context.Context, in RegressionInput) (Regression, error) {
	return call[Regression](ctx, c, "regression", in)
}

// MeanInput is values, and the lags up to which they may be correlated.
type MeanInput struct {
	Values []float64 `json:"values"`
	Lags   int       `json:"lags"`
}

// MeanTest has a one-sided p-value, against a true mean of at most zero.
type MeanTest struct {
	Mean          float64 `json:"mean"`
	StandardError float64 `json:"standard_error"`
	PValue        float64 `json:"p_value"`
}

// MeanAboveZero tests whether a mean is above zero.
func (c *Client) MeanAboveZero(ctx context.Context, in MeanInput) (MeanTest, error) {
	return call[MeanTest](ctx, c, "mean_above_zero", in)
}

// ReversionInput is a series such as a valuation ratio, one value per period.
type ReversionInput struct {
	Values []float64 `json:"values"`
}

// Reversion says whether, and how fast, a series returns to its average. HalfLife, in
// periods, means something only if Reverts is true.
type Reversion struct {
	Persistence float64 `json:"persistence"`
	Statistic   float64 `json:"statistic"`
	PValue      float64 `json:"p_value"`
	Reverts     bool    `json:"reverts"`
	HalfLife    float64 `json:"half_life"`
}

// Reversion measures how fast a series returns to its average, if it does at all.
func (c *Client) Reversion(ctx context.Context, in ReversionInput) (Reversion, error) {
	return call[Reversion](ctx, c, "reversion", in)
}
