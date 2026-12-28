package compute

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

const answers = `while read line; do i=$((i+1)); echo "{\"id\": $i, \"output\": {\"packages\": [], \"operations\": []}}"; done`

func TestState(t *testing.T) {
	for name, c := range map[string]struct {
		client *Client
		before State
		after  State
	}{
		"it answers":       {shell(t, answers), Unstarted, Ready},
		"it refuses input": {shell(t, `read line; echo '{"id": 1, "error": {"kind": "input", "message": "no"}}'; read line`), Unstarted, Ready},
		"it crashes":       {shell(t, "exit 3"), Unstarted, Failed},
		"it is missing": {NewClient(func(context.Context) (*exec.Cmd, error) { return nil, ErrUnavailable },
			Installed("/no/such/python", nil)), Unavailable, Unavailable},
	} {
		if got := c.client.State(); got != c.before {
			t.Errorf("%s: state %d before the first request, want %d", name, got, c.before)
		}
		_, _ = c.client.Describe(context.Background()) // only the state matters here
		if got := c.client.State(); got != c.after {
			t.Errorf("%s: state %d after a request, want %d", name, got, c.after)
		}
	}
}

func TestStateDuringAndAfterAnInterruptedRequest(t *testing.T) {
	c := shell(t, "exec sleep 60")
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	done := make(chan error)
	go func() {
		_, err := c.Describe(ctx)
		done <- err
	}()
	for c.State() != Busy && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	if ctx.Err() != nil {
		t.Error("the worker was never busy")
	}
	cancel()
	<-done
	if got := c.State(); got != Unstarted {
		t.Errorf("state %d after an interrupt, want %d", got, Unstarted)
	}
}
