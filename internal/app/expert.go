package app

import (
	"context"

	"github.com/anirudh-janga/market-predictions/internal/company"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// Summer forecasts the sum of the next steps of each past.
type Summer interface {
	SumAhead(ctx context.Context, pasts [][]float64, steps int) ([]float64, error)
}

// Expert is a pretrained model, with what the test of blending it in found. The zero Expert
// is never asked, and forecasts are made without it.
type Expert struct {
	Summer
	Tested []evidence.Blend
}

// ask returns the sum of a company's relative variances that the model expects over a horizon,
// or nil if there is nothing to ask.
func (x Expert) ask(ctx context.Context, r company.Risk, h domain.Horizon) (*float64, error) {
	past, ok := r.Past()
	if x.Summer == nil || !ok {
		return nil, nil
	}
	sums, err := x.SumAhead(ctx, [][]float64{past.Relative()}, h.Months())
	if err != nil {
		return nil, err
	}
	return &sums[0], nil
}
