package compute

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// realWorker starts the Python worker. It needs uv, and its packages on the first run.
func realWorker(t *testing.T) *Client {
	t.Helper()
	c := NewClient(Python(t.TempDir(), ""))
	t.Cleanup(c.Close)
	return c
}

// shell is a worker that runs a script, to misbehave in ways the real one does not.
func shell(t *testing.T, script string) *Client {
	t.Helper()
	c := NewClient(func(context.Context) (*exec.Cmd, error) { return exec.Command("sh", "-c", script), nil })
	t.Cleanup(c.Close)
	return c
}

func TestDescribe(t *testing.T) {
	c := realWorker(t)
	for range 2 { // the second call reuses the process
		got, err := c.Describe(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Packages) != 4 || len(got.Operations) == 0 {
			t.Errorf("got %+v", got)
		}
	}
}

func TestRefusedInput(t *testing.T) {
	c, ctx := realWorker(t), context.Background()
	for op, input := range map[string]any{
		"no such calculation": struct{}{},
		"describe":            map[string]int{"extra": 1},
	} {
		if _, err := call[Description](ctx, c, op, input); !errors.Is(err, ErrInput) {
			t.Errorf("%s: got %v, want ErrInput", op, err)
		}
	}
	if _, err := call[Description](ctx, c, "describe", math.NaN()); !errors.Is(err, ErrInput) {
		t.Errorf("NaN: got %v, want ErrInput", err)
	}
	if _, err := c.Describe(ctx); err != nil {
		t.Errorf("after refusing input the worker failed: %v", err)
	}
}

func TestCrashIsReportedAndRepaired(t *testing.T) {
	c := shell(t, "read line; echo last words >&2; exit 3")
	for range 2 { // the second call starts a new process
		if _, err := c.Describe(context.Background()); err == nil || !strings.Contains(err.Error(), "last words") {
			t.Errorf("got %v, want the worker's last words", err)
		}
	}
}

func TestUnexpectedAnswers(t *testing.T) {
	for name, line := range map[string]string{
		"not JSON":     `hello`,
		"wrong id":     `{"id": 99, "output": {}}`,
		"extra field":  `{"id": 1, "output": {"surprise": 1}}`,
		"no output":    `{"id": 1}`,
		"worker error": `{"id": 1, "error": {"kind": "internal", "message": "boom"}}`,
	} {
		c := shell(t, "read line; echo '"+line+"'; read line")
		if got, err := c.Describe(context.Background()); err == nil {
			t.Errorf("%s: accepted as %+v", name, got)
		}
	}
}

func TestInterruptStopsTheWorker(t *testing.T) {
	c := shell(t, "exec sleep 60")
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.Describe(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}
	if waited := time.Since(start); waited > 10*time.Second {
		t.Errorf("stopping took %v", waited)
	}
}

func TestMissingPython(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := NewClient(Python(t.TempDir(), "")).Describe(context.Background()); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "uv") {
		t.Errorf("without uv: got %v, want ErrUnavailable with advice", err)
	}
	if _, err := NewClient(Python(t.TempDir(), "/no/such/python")).Describe(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without Python: got %v, want ErrUnavailable", err)
	}
}
