package compute

import "context"

// SimulationInput is past log returns, one per month, and the paths to draw. Growth is the
// average log return per month that the paths are given, in place of the past one.
type SimulationInput struct {
	Returns []float64 `json:"returns"`
	Growth  float64   `json:"growth"`
	Months  int       `json:"months"`
	Paths   int       `json:"paths"`
	Seed    int       `json:"seed"`
}

// Simulation has a band for each year and for the end. Loss is the share of paths that end
// below the start. Fall is the median of the deepest falls from an earlier high.
type Simulation struct {
	Bands              []Band  `json:"bands"`
	Loss               float64 `json:"loss"`
	Fall               float64 `json:"fall"`
	ChangingVolatility bool    `json:"changing_volatility"`
}

// Band is where the value stands after some months, as multiples of the value at the
// start: the 5th, 25th, 50th, 75th and 95th percentile.
type Band struct {
	Months int     `json:"months"`
	Low    float64 `json:"low"`
	Lower  float64 `json:"lower"`
	Middle float64 `json:"middle"`
	Upper  float64 `json:"upper"`
	High   float64 `json:"high"`
}

// Simulation draws price paths from past shocks. It pictures its assumptions and is not a
// tested forecast.
func (c *Client) Simulation(ctx context.Context, in SimulationInput) (Simulation, error) {
	return call[Simulation](ctx, c, "simulation", in)
}
