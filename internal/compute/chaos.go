package compute

import "context"

// EntropyInput is a series, and how many successive values form a pattern.
type EntropyInput struct {
	Values []float64 `json:"values"`
	Order  int       `json:"order"`
}

// Entropy is 1 for pure noise and 0 for a series that always rises.
type Entropy struct {
	Entropy float64 `json:"entropy"`
}

// PermutationEntropy measures how evenly the orderings of successive values occur.
func (c *Client) PermutationEntropy(ctx context.Context, in EntropyInput) (Entropy, error) {
	return call[Entropy](ctx, c, "permutation_entropy", in)
}

// MemoryInput is a series, and the sizes of the boxes in which trends are removed.
type MemoryInput struct {
	Values []float64 `json:"values"`
	Boxes  []int     `json:"boxes"`
}

// Memory has an exponent of about 0.5 without memory, above when moves persist, and below
// when they reverse.
type Memory struct {
	Exponent float64 `json:"exponent"`
}

// LongMemory estimates long memory by detrended fluctuation analysis.
func (c *Client) LongMemory(ctx context.Context, in MemoryInput) (Memory, error) {
	return call[Memory](ctx, c, "long_memory", in)
}

// NonlinearityInput is a series and the settings of the comparison. Points are made of
// Dimension successive values. Points fewer than Exclude steps apart are not neighbours.
// Steps is how long the separation of neighbours is followed.
type NonlinearityInput struct {
	Values     []float64 `json:"values"`
	Dimension  int       `json:"dimension"`
	Exclude    int       `json:"exclude"`
	Neighbours int       `json:"neighbours"`
	Steps      int       `json:"steps"`
	Surrogates int       `json:"surrogates"`
	Seed       int       `json:"seed"`
}

// Nonlinearity compares a series with linear imitations of it. PValue is the chance of
// predicting this well if there were only linear correlation.
type Nonlinearity struct {
	PredictionError       float64 `json:"prediction_error"`
	SurrogateError        float64 `json:"surrogate_error"`
	PValue                float64 `json:"p_value"`
	Lyapunov              float64 `json:"lyapunov"`
	SurrogateLyapunovLow  float64 `json:"surrogate_lyapunov_low"`
	SurrogateLyapunovHigh float64 `json:"surrogate_lyapunov_high"`
}

// Nonlinearity asks whether similar moments predict the next value better than they do in
// linear imitations of the series.
func (c *Client) Nonlinearity(ctx context.Context, in NonlinearityInput) (Nonlinearity, error) {
	return call[Nonlinearity](ctx, c, "nonlinearity", in)
}
