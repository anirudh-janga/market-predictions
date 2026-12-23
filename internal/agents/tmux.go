package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrNoTmux means that the program does not run inside tmux.
var ErrNoTmux = errors.New("agents need tmux: start tmux, and marketpred inside it")

// Tmux opens windows in the session that the program runs in.
type Tmux struct {
	program string
	pane    string
	path    string // search path for the commands, if not the program's own
}

// FindTmux returns the tmux around this program. The function reads environment variables.
func FindTmux(getenv func(string) string) (Tmux, error) {
	pane := getenv("TMUX_PANE")
	if getenv("TMUX") == "" || pane == "" {
		return Tmux{}, ErrNoTmux
	}
	program, err := exec.LookPath("tmux")
	if err != nil {
		return Tmux{}, fmt.Errorf("%w: %w", ErrNoTmux, err)
	}
	return Tmux{program: program, pane: pane}, nil
}

// Open starts the command in a new window after the current one, and switches to it. The
// window stays if the command fails, so that its message can be read.
func (t Tmux) Open(ctx context.Context, r Run) error {
	here, err := t.run(ctx, "display-message", "-p", "-t", t.pane, "#{window_id}")
	if err != nil {
		return fmt.Errorf("find the tmux window: %w", err)
	}
	args := []string{"new-window", "-a", "-t", here, "-n", r.name, "-P", "-F", "#{window_id}"}
	for _, s := range r.settings {
		args = append(args, "-e", s)
	}
	// tmux gives the window the search path of the command that opens it, whatever -e says.
	t.path = r.path
	window, err := t.run(ctx, append(append(args, "--"), r.words...)...)
	if err != nil {
		return fmt.Errorf("open a tmux window: %w", err)
	}
	for option, value := range map[string]string{
		"remain-on-exit":        "failed",
		"remain-on-exit-format": "", // the usual line would push the message off the screen
	} {
		if _, err := t.run(ctx, "set-option", "-w", "-t", window, option, value); err != nil {
			return fmt.Errorf("the agent ended at once: %w", err)
		}
	}
	return nil
}

// run passes the words on as they are. With more than one word after "--", tmux does not
// use a shell either.
func (t Tmux) run(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, t.program, args...)
	if t.path != "" {
		cmd.Env = append(os.Environ(), "PATH="+t.path)
	}
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, text)
	}
	return text, nil
}
