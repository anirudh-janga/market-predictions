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
	"sync/atomic"
	"time"
)

// ErrInput means that the worker refused the input of a calculation.
var ErrInput = errors.New("invalid input")

// ErrUnavailable means that no worker can be started on this computer.
var ErrUnavailable = errors.New("calculations are not available")

// ErrClosed means that the client was closed before or during the calculation.
var ErrClosed = errors.New("calculations have ended")

const protocolVersion = 1

// Client starts the worker when it is first needed, and again after it failed. It is safe
// for concurrent use; calculations run one after the other.
type Client struct {
	command   Command
	installed func() bool
	state     atomic.Int32 // a State, read while a calculation runs
	close     func()
	closed    <-chan struct{}
	turn      chan struct{} // holds a token while a calculation runs, which guards the rest
	worker    *worker
	calls     int
}

// Command prepares the process of a worker.
type Command func(context.Context) (*exec.Cmd, error)

// NewClient returns a client for the worker that the command starts. The check says whether
// the command can be expected to work, before it is first used.
func NewClient(command Command, installed func() bool) *Client {
	closed := make(chan struct{})
	return &Client{
		command: command, installed: installed, turn: make(chan struct{}, 1),
		closed: closed, close: sync.OnceFunc(func() { close(closed) }),
	}
}

// Close ends the calculation that is running, if any, and stops the worker. Later calls
// are refused.
func (c *Client) Close() {
	c.close()
	c.turn <- struct{}{}
	defer func() { <-c.turn }()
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
	raw, err := c.roundTrip(ctx, op, withoutNil(input))
	if err != nil {
		return out, fmt.Errorf("calculate %s: %w", op, err)
	}
	if err := decode(raw, &out); err != nil {
		return out, fmt.Errorf("calculate %s: read output: %w", op, err)
	}
	return out, nil
}

func (c *Client) roundTrip(ctx context.Context, op string, input any) (json.RawMessage, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	select {
	case c.turn <- struct{}{}:
		defer func() { <-c.turn }()
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.closed:
		return nil, ErrClosed
	}
	go func() {
		select {
		case <-c.closed:
			cancel(ErrClosed)
		case <-ctx.Done():
		}
	}()
	c.calls++
	line, err := json.Marshal(request{protocolVersion, c.calls, op, input})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInput, err)
	}
	c.state.Store(int32(Busy))
	answer, err := c.ask(ctx, append(line, '\n'))
	c.settle(ctx, err)
	if err != nil {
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

// ask starts the worker if needed and asks it. A worker that has answered before may have
// been stopped from outside since, so the request is then repeated once with a new one.
func (c *Client) ask(ctx context.Context, line []byte) (response, error) {
	reused := c.worker != nil
	answer, err := c.askOnce(ctx, line)
	if reused && errors.Is(err, errStopped) {
		return c.askOnce(ctx, line)
	}
	return answer, err
}

func (c *Client) askOnce(ctx context.Context, line []byte) (response, error) {
	if ctx.Err() != nil {
		return response{}, context.Cause(ctx)
	}
	if err := c.start(ctx); err != nil {
		return response{}, err
	}
	answer, err := c.worker.ask(ctx, line)
	if err == nil && answer.ID != c.calls {
		err = fmt.Errorf("the worker answered request %d instead of %d", answer.ID, c.calls)
	}
	if err != nil {
		c.stop() // what it would say next cannot be trusted
	}
	return answer, err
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

// errStopped means that the process ended instead of answering.
var errStopped = errors.New("the worker stopped")

// worker is a running process.
type worker struct {
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     io.ReadCloser
	lines   *bufio.Reader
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
	w := &worker{cmd: cmd, in: in, out: out, lines: bufio.NewReader(out), message: &tail{}}
	cmd.Stderr = w.message
	cmd.WaitDelay = time.Second // do not wait longer for processes that the worker started
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return w, nil
}

// ask sends a request and waits for the response. Ending the context ends the process.
func (w *worker) ask(ctx context.Context, line []byte) (response, error) {
	defer context.AfterFunc(ctx, w.kill)()
	_, writeErr := w.in.Write(line)
	answer, err := w.lines.ReadBytes('\n')
	if ctx.Err() != nil {
		return response{}, context.Cause(ctx)
	}
	if err := errors.Join(writeErr, err); err != nil {
		w.stop() // its last words are complete only once it has ended
		return response{}, fmt.Errorf("%w: %w\n%s", errStopped, err, w.message)
	}
	var out response
	return out, json.Unmarshal(answer, &out)
}

// kill ends the process, and the wait for its answer even if a child holds the output open.
func (w *worker) kill() {
	_ = w.cmd.Process.Kill()
	_ = w.out.Close()
}

// stop ends the process and waits for that. It may be repeated.
func (w *worker) stop() {
	_ = w.in.Close()
	w.kill()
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
