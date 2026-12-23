package compute

import "context"

// Description is what the worker says about itself.
type Description struct {
	Packages   []string    `json:"packages"`
	Operations []Operation `json:"operations"`
}

// Operation is a calculation, with the shapes of its input and output as JSON.
type Operation struct {
	Name   string `json:"name"`
	Input  string `json:"input"`
	Output string `json:"output"`
}

// Describe asks the worker which calculations and packages it has.
func (c *Client) Describe(ctx context.Context) (Description, error) {
	return call[Description](ctx, c, "describe", struct{}{})
}
