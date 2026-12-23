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
	found, err := t.run(ctx, "display-message", "-p", "-t", t.pane, "#{window_id} #{version}")
	if err != nil {
		return fmt.Errorf("find the tmux window: %w", err)
	}
	here, version, _ := strings.Cut(found, " ")
	if tooOld(version) { // it would start the agent, and then fail on an option
		return fmt.Errorf("tmux %s is too old: 3.2 or later is needed", version)
	}
	args := []string{"new-window", "-a", "-t", here, "-n", r.name}
	for _, s := range r.settings {
		args = append(args, "-e", literal(s))
	}
	args = append(args, "--")
	for _, w := range r.words {
		args = append(args, literal(w))
	}
	args = append(args,
		// In the same call, so that they hold before the command can end.
		";", "set-option", "-w", "remain-on-exit", "failed",
		// The usual line would push the message off the screen. Before tmux 3.3 it stays.
		";", "set-option", "-w", "-q", "remain-on-exit-format", "",
	)
	// tmux gives the window the search path of the command that opens it, whatever -e says.
	t.path = r.path
	if _, err := t.run(ctx, args...); err != nil {
		return fmt.Errorf("open a tmux window: %w", err)
	}
	return nil
}

// tooOld reports whether a version such as 3.1c is before 3.2. Unusual ones, such as those
// of development builds, are taken to be new.
func tooOld(version string) bool {
	var major, minor int
	if n, _ := fmt.Sscanf(version, "%d.%d", &major, &minor); n < 2 {
		return false
	}
	return major < 3 || major == 3 && minor < 2
}

// literal keeps tmux from taking a semicolon at the end of a word as the end of a command.
func literal(word string) string {
	if start, ok := strings.CutSuffix(word, ";"); ok {
		return start + `\;`
	}
	return word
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
