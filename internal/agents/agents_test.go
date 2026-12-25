package agents_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/agents"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/plugin"
)

// setup returns a setup for a program whose file has another name than usual, and the
// directory of its plugin.
func setup(t *testing.T) (s agents.Setup, plugin string) {
	t.Helper()
	dir := t.TempDir()
	program := filepath.Join(dir, "my build")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho this one\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s, err := agents.NewSetup(dir, program, "MARKETPRED_DB=/data/m.db;")
	if err != nil {
		t.Fatal(err)
	}
	found, err := filepath.Glob(filepath.Join(dir, "plugin-*"))
	if err != nil || len(found) != 1 {
		t.Fatalf("the plugin is in %v, %v", found, err)
	}
	return s, found[0]
}

func ticker(t *testing.T) domain.Ticker {
	t.Helper()
	out, err := domain.NewTicker("AAPL")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func task(t *testing.T, skill string, tickers ...domain.Ticker) agents.Task {
	t.Helper()
	out, err := agents.NewTask(skill, tickers...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// fakes puts programs with the agents' names first in the search path. Each writes its
// arguments, one per line, and the settings it was given.
func fakes(t *testing.T, script string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	for _, name := range []string{"claude", "opencode", "agy"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return dir
}

func TestCommands(t *testing.T) {
	dir := fakes(t, "")
	s, plugin := setup(t)
	want := map[string]string{
		"Claude Code": dir + "/claude --plugin-dir " + plugin + " '/marketpred:analyse-company AAPL'",
		"OpenCode":    dir + "/opencode --prompt 'Use the skill analyse-company. AAPL'",
		"Antigravity": dir + "/agy -i '/analyse-company AAPL'",
	}
	for _, a := range agents.All() {
		run, err := a.Prepare(s, task(t, "analyse-company", ticker(t)), "/bin")
		if err != nil || run.String() != want[a.Name()] {
			t.Errorf("%s: %s, %v; want %s", a.Name(), run, err, want[a.Name()])
		}
	}
}

func TestAgentThatIsNotInstalled(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	a := agents.All()[0]
	if a.Installed() {
		t.Error("an agent was found in an empty directory")
	}
	s, _ := setup(t)
	if _, err := a.Prepare(s, task(t, "daily-refresh"), ""); err == nil {
		t.Error("an agent that is missing was prepared")
	}
}

func TestTasksThatMakeNoSense(t *testing.T) {
	if _, err := agents.NewTask("delete-everything"); err == nil {
		t.Error("an unknown skill was accepted")
	}
	for _, skill := range []string{"analyse-company", "research-company"} {
		if _, err := agents.NewTask(skill); err == nil {
			t.Errorf("%s was accepted without a company", skill)
		}
	}
}

func TestEverySkillIsInThePlugin(t *testing.T) {
	entries, err := plugin.Files.ReadDir("skills")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, e := range entries {
		found = append(found, e.Name())
	}
	if want := slices.Sorted(slices.Values(agents.Skills())); !slices.Equal(found, want) {
		t.Errorf("the plugin has %v, the program offers %v", found, want)
	}
}

// server starts a tmux server of its own and returns what a program inside it would see.
func server(t *testing.T) (getenv func(string) string, tmux func(...string) string) {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "s")
	tmux = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-S", socket, "-f", "/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	// A second session, created last, is the one tmux would choose if not told otherwise.
	pane := tmux("new-session", "-d", "-s", "mine", "-P", "-F", "#{pane_id}", "sleep", "60")
	tmux("new-session", "-d", "-s", "other", "sleep", "60")
	t.Cleanup(func() { tmux("kill-server") })
	t.Setenv("TMUX", socket+",1,0")
	t.Setenv("TMUX_PANE", pane)
	return os.Getenv, tmux
}

func open(t *testing.T, a agents.Agent, s agents.Setup, getenv func(string) string) {
	t.Helper()
	window, err := agents.FindTmux(getenv)
	if err != nil {
		t.Fatal(err)
	}
	run, err := a.Prepare(s, task(t, "analyse-company", ticker(t)), os.Getenv("PATH"))
	if err != nil {
		t.Fatal(err)
	}
	if err := window.Open(context.Background(), run); err != nil {
		t.Fatal(err)
	}
}

func TestOpenInTheSameSession(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	fakes(t, `{ for w in "$@"; do echo "$w"; done; echo "$MARKETPRED_DB"; market; } > '`+seen+`.part'; mv '`+seen+`.part' '`+seen+`'; sleep 60`)
	getenv, tmux := server(t)
	s, plugin := setup(t)
	open(t, agents.All()[0], s, getenv)

	got := strings.Split(eventually(t, func() (string, bool) {
		text, err := os.ReadFile(seen)
		return string(text), err == nil
	}), "\n")
	if want := []string{"--plugin-dir", plugin, "/marketpred:analyse-company AAPL", "/data/m.db;", "this one", ""}; !slices.Equal(got, want) {
		t.Errorf("the agent saw %q, want %q", got, want)
	}
	if names := tmux("list-windows", "-t", "mine", "-F", "#{window_name}"); !strings.Contains(names, "analyse-company") {
		t.Errorf("the session's windows are %q", names)
	}
}

func TestFailureStaysOnScreen(t *testing.T) {
	fakes(t, "echo please log in; exit 1")
	getenv, tmux := server(t)
	s, _ := setup(t)
	open(t, agents.All()[1], s, getenv)
	eventually(t, func() (string, bool) {
		text := tmux("capture-pane", "-p", "-t", "mine:analyse-company")
		return text, strings.Contains(text, "please log in") &&
			tmux("list-panes", "-t", "mine:analyse-company", "-F", "#{pane_dead}") == "1"
	})
}

func eventually(t *testing.T, check func() (string, bool)) string {
	t.Helper()
	last := ""
	for range 200 {
		text, ok := check()
		if ok {
			return text
		}
		last = text
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("it did not happen; last seen: %q", last)
	return ""
}

func TestOutsideTmux(t *testing.T) {
	if _, err := agents.FindTmux(func(string) string { return "" }); !errors.Is(err, agents.ErrNoTmux) {
		t.Errorf("got %v, want ErrNoTmux", err)
	}
}

func TestLauncher(t *testing.T) {
	fakes(t, `echo "python is $MARKETPRED_PYTHON"; sleep 60`)
	tmuxOnly, tmux := server(t)
	getenv := func(name string) string {
		if name == "MARKETPRED_PYTHON" {
			return "/venv/python"
		}
		return tmuxOnly(name)
	}
	dir := filepath.Join(t.TempDir(), "with space")
	l := agents.NewLauncher(dir, "/opt/marketpred", "/data/m.db", getenv)
	for _, o := range l.Options() {
		if o.Missing != "" {
			t.Errorf("%s: %s", o.Name, o.Missing)
		}
	}
	run, err := l.Prepare("Antigravity", "daily-refresh", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(run.Needs(), "agy plugin install '"+dir) {
		t.Errorf("the user is told %q", run.Needs())
	}
	if err := l.Start(context.Background(), run); err != nil {
		t.Fatal(err)
	}
	if names := tmux("list-windows", "-t", "mine", "-F", "#{window_name}"); !strings.Contains(names, "daily-refresh") {
		t.Errorf("the session's windows are %q", names)
	}
	eventually(t, func() (string, bool) {
		text := tmux("capture-pane", "-p", "-t", "mine")
		return text, strings.Contains(text, "python is /venv/python")
	})
	for _, bad := range [][3]string{{"Nobody", "daily-refresh", ""}, {"Claude Code", "x", ""}, {"Claude Code", "analyse-company", "?"}} {
		if _, err := l.Prepare(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%q was prepared", bad)
		}
	}
	outside := agents.NewLauncher(dir, "/opt/marketpred", "/data/m.db", func(string) string { return "" })
	if o := outside.Options()[0]; !strings.Contains(o.Missing, "start tmux") {
		t.Errorf("outside tmux: %+v", o)
	}
}

func TestAnOldTmuxStartsNothing(t *testing.T) {
	dir := fakes(t, "sleep 60")
	calls := filepath.Join(dir, "calls")
	old := "#!/bin/sh\necho \"$1\" >> '" + calls + "'\necho '@1 3.1c'\n"
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(old), 0o700); err != nil { //nolint:gosec // it must run
		t.Fatal(err)
	}
	inside := func(string) string { return "%1" }
	l := agents.NewLauncher(t.TempDir(), "/opt/marketpred", "/data/m.db", inside)
	run, err := l.Prepare("Claude Code", "daily-refresh", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Start(context.Background(), run); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Errorf("got %v", err)
	}
	if got, err := os.ReadFile(calls); err != nil || string(got) != "display-message\n" {
		t.Errorf("tmux was asked to %q, %v", got, err)
	}
}
