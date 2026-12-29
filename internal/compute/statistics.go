package compute

import "context"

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
