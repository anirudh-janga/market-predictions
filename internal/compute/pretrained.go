package compute

import (
	"context"
	"fmt"
)

// Pretrained asks a published model, Chronos-3, for forecasts. It has a worker of its own, so
// that a download or a slow forecast does not hold up other calculations. The first use may
// take minutes.
type Pretrained struct{ client *Client }

// NewPretrained returns a client for the worker that the command starts. The check says
// whether the command can be expected to work.
func NewPretrained(command Command, installed func() bool) *Pretrained {
	return &Pretrained{NewClient(command, installed)}
}

// State returns the state of its worker.
func (p *Pretrained) State() State { return p.client.State() }

// Close stops it. Later calls are refused.
func (p *Pretrained) Close() { p.client.Close() }

type sumInput struct {
	Pasts [][]float64 `json:"pasts"`
	Steps int         `json:"steps"`
}

type sumOutput struct {
	Medians []float64 `json:"medians"`
}

// SumAhead returns the median forecast of the sum of the next steps of each past, oldest
// value first. Each past is forecast by itself.
func (p *Pretrained) SumAhead(ctx context.Context, pasts [][]float64, steps int) ([]float64, error) {
	out, err := call[sumOutput](ctx, p.client, "sum_ahead", sumInput{pasts, steps})
	if err != nil {
		return nil, err
	}
	if len(out.Medians) != len(pasts) {
		return nil, fmt.Errorf("the model answered %d pasts instead of %d", len(out.Medians), len(pasts))
	}
	return out.Medians, nil
}
