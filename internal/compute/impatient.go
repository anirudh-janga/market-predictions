package compute

import (
	"context"
	"errors"
	"sync/atomic"
	"time"
)

// ErrLate means that a model did not answer in time, as while it is being downloaded. It goes
// on in the background, so it can answer later.
var ErrLate = errors.New("the model is still being prepared")

// Impatient asks a pretrained model without waiting longer than a limit.
type Impatient struct {
	model *Pretrained
	limit time.Duration
	late  atomic.Bool // while a question that took too long is still running
}

// NewImpatient returns a client that waits up to the limit.
func NewImpatient(model *Pretrained, limit time.Duration) *Impatient {
	return &Impatient{model: model, limit: limit}
}

type sums struct {
	medians []float64
	err     error
}

// SumAhead is that of Pretrained, or ErrLate. While an earlier question is late it fails at
// once, so that many companies do not each wait.
func (i *Impatient) SumAhead(ctx context.Context, pasts [][]float64, steps int) ([]float64, error) {
	if i.late.Load() {
		return nil, ErrLate
	}
	answer := make(chan sums, 1)
	go func() {
		// Giving up would stop the worker and with it a download. Closing the model still does.
		medians, err := i.model.SumAhead(context.WithoutCancel(ctx), pasts, steps)
		answer <- sums{medians, err}
		i.late.Store(false)
	}()
	timer := time.NewTimer(i.limit)
	defer timer.Stop()
	select {
	case a := <-answer:
		return a.medians, a.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	i.late.Store(true)
	select {
	case a := <-answer: // it came just now, and may have cleared the mark before it was set
		i.late.Store(false)
		return a.medians, a.err
	default:
		return nil, ErrLate
	}
}
