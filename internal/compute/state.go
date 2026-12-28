package compute

import (
	"context"
	"errors"
	"os/exec"
)

// State says whether the worker can calculate.
type State int

// The states of a worker.
const (
	Unstarted   State = iota // it starts when it is first needed
	Busy                     // starting or calculating
	Ready                    // it has answered and waits for more
	Failed                   // it stopped or could not be understood; the next calculation starts another
	Unavailable              // it cannot be started on this computer
)

// Installed returns a check for the program that starts the worker: the interpreter, or uv
// if none is given. It is quick, and does not look for the packages.
func Installed(interpreter string, uv Program) func() bool {
	if interpreter == "" {
		return uv.Available
	}
	return func() bool {
		_, err := exec.LookPath(interpreter)
		return err == nil
	}
}

// State returns the state without waiting for a calculation and without starting a worker.
func (c *Client) State() State {
	now := State(c.state.Load())
	if now == Unstarted && !c.installed() {
		return Unavailable
	}
	return now
}

// settle notes the state after a request, given how that ended.
func (c *Client) settle(ctx context.Context, err error) {
	state := Unstarted
	switch {
	case err != nil && ctx.Err() == nil && errors.Is(err, ErrUnavailable):
		state = Unavailable
	case err != nil && ctx.Err() == nil:
		state = Failed
	case c.worker != nil: // an interrupted request may have ended it
		state = Ready
	}
	c.state.Store(int32(state))
}
