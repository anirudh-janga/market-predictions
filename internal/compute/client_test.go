package compute

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// scriptDir is shared, because uv prepares the packages anew for each place.
var scriptDir string

// shared is a real worker for tests that only calculate, because starting one takes seconds.
var shared *Client

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "compute")
	if err != nil {
		panic(err)
	}
	scriptDir = dir
	shared = NewClient(Python(scriptDir, "", onPath{}), Installed("", onPath{}))
	code := m.Run()
	shared.Close()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// realWorker starts the Python worker. It needs uv, and its packages on the first run.
func realWorker(t *testing.T) *Client {
	t.Helper()
	c := NewClient(Python(scriptDir, "", onPath{}), Installed("", onPath{}))
	t.Cleanup(c.Close)
	return c
}

// shell is a worker that runs a script, to misbehave in ways the real one does not.
func shell(t *testing.T, script string) *Client {
	t.Helper()
	c := NewClient(func(context.Context) (*exec.Cmd, error) { return exec.Command("sh", "-c", script), nil }, Installed("sh", nil))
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
		"null output":  `{"id": 1, "output": null}`,
		"lacks field":  `{"id": 1, "output": {"packages": []}}`,
		"lacks nested": `{"id": 1, "output": {"packages": [], "operations": [{"name": "x", "input": ""}]}}`,
		"worker error": `{"id": 1, "error": {"kind": "internal", "message": "boom"}}`,
	} {
		c := shell(t, "read line; echo '"+line+"'; read line")
		if got, err := c.Describe(context.Background()); err == nil {
			t.Errorf("%s: accepted as %+v", name, got)
		}
	}
}

// patience is longer than any test should take, and shorter than the workers sleep.
const patience = 10 * time.Second

func TestInterruptStopsTheWorker(t *testing.T) {
	for name, script := range map[string]string{
		"the worker is busy":  "exec sleep 60",
		"its child is busy":   "sleep 60; true",
		"it was asked before": `read line; echo '{"id": 1, "output": {"packages": [], "operations": []}}'; exec sleep 60`,
	} {
		c := shell(t, script)
		if strings.Contains(script, "echo") {
			if _, err := c.Describe(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		start := time.Now()
		if _, err := c.Describe(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: got %v, want DeadlineExceeded", name, err)
		}
		cancel()
		if waited := time.Since(start); waited > patience {
			t.Errorf("%s: stopping took %v", name, waited)
		}
	}
}

func TestWaitingForATurnCanBeInterrupted(t *testing.T) {
	c := realWorker(t)
	if _, err := c.Describe(context.Background()); err != nil {
		t.Fatal(err)
	}
	running := c.worker
	c.turn <- struct{}{} // another calculation is running
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Describe(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}
	<-c.turn
	if _, err := c.Describe(context.Background()); err != nil || c.worker != running {
		t.Errorf("giving up a turn disturbed the worker: %v", err)
	}
}

func TestCloseEndsWhatIsRunning(t *testing.T) {
	c := shell(t, "exec sleep 60")
	done := make(chan error)
	go func() {
		_, err := c.Describe(context.Background())
		done <- err
	}()
	for len(c.turn) == 0 {
		time.Sleep(time.Millisecond)
	}
	c.Close()
	if err := <-done; !errors.Is(err, ErrClosed) {
		t.Errorf("the running call got %v, want ErrClosed", err)
	}
	if _, err := c.Describe(context.Background()); !errors.Is(err, ErrClosed) {
		t.Errorf("a later call got %v, want ErrClosed", err)
	}
}

func TestWorkerKilledWhileIdleIsReplaced(t *testing.T) {
	c, ctx := realWorker(t), context.Background()
	if _, err := c.Describe(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.worker.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Describe(ctx); err != nil {
		t.Errorf("the next call failed: %v", err)
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("MARKETPRED_SEC_CONTACT", "someone")
	t.Setenv("PYTHONPATH", "/elsewhere")
	for _, entry := range environment() {
		if strings.HasPrefix(entry, "MARKETPRED_SEC_CONTACT=") || strings.HasPrefix(entry, "PYTHONPATH=") {
			t.Errorf("the worker is given %s", entry)
		}
	}
}

func TestInterruptedInstallIsNotUnavailable(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := output(ctx, "sleep", "60"); !errors.Is(err, context.Canceled) || errors.Is(err, ErrUnavailable) {
		t.Errorf("got %v, want Canceled only", err)
	}
}

func TestPythonWithoutPackages(t *testing.T) {
	python := filepath.Join(t.TempDir(), "python")
	script := "#!/bin/sh\necho 'the package scipy is missing' >&2\nexit 1\n"
	if err := os.WriteFile(python, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := NewClient(Python(t.TempDir(), python, nil), Installed(python, nil)).Describe(context.Background())
	if !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "scipy") {
		t.Errorf("got %v, want ErrUnavailable naming scipy", err)
	}
}

// onPath is uv as installed on this computer. Tests do not download it.
type onPath struct{}

func (onPath) Path(context.Context) (string, error) { return exec.LookPath("uv") }
func (onPath) Available() bool {
	_, err := exec.LookPath("uv")
	return err == nil
}

func TestMissingPython(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := NewClient(Python(t.TempDir(), "", onPath{}), Installed("", onPath{})).Describe(context.Background()); !errors.Is(err, ErrUnavailable) || !strings.Contains(err.Error(), "uv") {
		t.Errorf("without uv: got %v, want ErrUnavailable with advice", err)
	}
	if _, err := NewClient(Python(t.TempDir(), "/no/such/python", nil), Installed("/no/such/python", nil)).Describe(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("without Python: got %v, want ErrUnavailable", err)
	}
}
