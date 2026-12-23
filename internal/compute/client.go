// Package compute runs calculations in Python, where the numerical libraries are. A worker
// process answers one JSON request at a time. It sees only the data in the request, so
// whoever calls decides what may be known.
package compute

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

// ErrInput means that the worker refused the input of a calculation.
var ErrInput = errors.New("invalid input")

// ErrUnavailable means that no worker can be started on this computer.
var ErrUnavailable = errors.New("calculations are not available")

const protocolVersion = 1

// Client starts the worker when it is first needed, and again after it failed. It is safe
// for concurrent use; calculations run one after the other.
type Client struct {
	mu      sync.Mutex
	command Command
	worker  *worker
	calls   int
}

// Command prepares the process of a worker.
type Command func(context.Context) (*exec.Cmd, error)

// NewClient returns a client for the worker that the command starts.
func NewClient(command Command) *Client { return &Client{command: command} }

// Close stops the worker.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stop()
}

func (c *Client) stop() {
	if c.worker != nil {
		c.worker.stop()
		c.worker = nil
	}
}

type request struct {
	Protocol int    `json:"protocol"`
	ID       int    `json:"id"`
	Op       string `json:"op"`
	Input    any    `json:"input"`
}

type response struct {
	ID     int             `json:"id"`
	Output json.RawMessage `json:"output"`
	Error  *struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
	} `json:"error"`
}

// call runs one calculation and decodes its output into a value of type Out.
func call[Out any](ctx context.Context, c *Client, op string, input any) (Out, error) {
	var out Out
	raw, err := c.roundTrip(ctx, op, input)
	if err != nil {
		return out, fmt.Errorf("calculate %s: %w", op, err)
	}
	if err := decodeStrictly(raw, &out); err != nil {
		return out, fmt.Errorf("calculate %s: read output: %w", op, err)
	}
	return out, nil
}

func (c *Client) roundTrip(ctx context.Context, op string, input any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	line, err := json.Marshal(request{protocolVersion, c.calls, op, input})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInput, err)
	}
	if err := c.start(ctx); err != nil {
		return nil, err
	}
	answer, err := c.worker.ask(ctx, append(line, '\n'))
	if err == nil && answer.ID != c.calls {
		err = fmt.Errorf("the worker answered request %d instead of %d", answer.ID, c.calls)
	}
	if err != nil {
		c.stop() // what it would say next cannot be trusted
		return nil, err
	}
	switch {
	case answer.Error == nil:
		return answer.Output, nil
	case answer.Error.Kind == "input":
		return nil, fmt.Errorf("%w: %s", ErrInput, answer.Error.Message)
	default:
		return nil, errors.New(answer.Error.Message)
	}
}

func (c *Client) start(ctx context.Context) error {
	if c.worker != nil {
		return nil
	}
	cmd, err := c.command(ctx)
	if err != nil {
		return err
	}
	c.worker, err = startWorker(cmd)
	return err
}

// worker is a running process.
type worker struct {
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     *bufio.Reader
	message *tail
}

func startWorker(cmd *exec.Cmd) (*worker, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	w := &worker{cmd: cmd, in: in, out: bufio.NewReader(out), message: &tail{}}
	cmd.Stderr = w.message
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return w, nil
}

// ask sends a request and waits for the response. Ending the context ends the process.
func (w *worker) ask(ctx context.Context, line []byte) (response, error) {
	defer context.AfterFunc(ctx, func() { _ = w.cmd.Process.Kill() })()
	_, writeErr := w.in.Write(line)
	answer, err := w.out.ReadBytes('\n')
	if ctx.Err() != nil {
		return response{}, ctx.Err()
	}
	if err := errors.Join(writeErr, err); err != nil {
		w.stop() // its last words are complete only once it has ended
		return response{}, fmt.Errorf("the worker stopped: %w\n%s", err, w.message)
	}
	var out response
	return out, json.Unmarshal(answer, &out)
}

// stop ends the process. It may be repeated.
func (w *worker) stop() {
	_ = w.in.Close()
	_ = w.cmd.Process.Kill()
	_ = w.cmd.Wait()
}

// tail keeps the end of what is written to it.
type tail struct{ text []byte }

const tailLength = 2000

func (t *tail) Write(p []byte) (int, error) {
	t.text = append(t.text, p...)
	t.text = t.text[max(0, len(t.text)-tailLength):]
	return len(p), nil
}

func (t *tail) String() string { return string(t.text) }
