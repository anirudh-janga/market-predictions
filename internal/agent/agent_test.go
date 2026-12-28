package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/agent"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/plugin"
)

// fake puts a shell script in the place of Claude Code, and returns an agent that runs it.
func fake(t *testing.T, script string) *agent.ClaudeCode {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // it must run
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return agent.NewClaudeCode(t.TempDir(), "/opt/my market", "/data/m.db")
}

func apple(t *testing.T) domain.Ticker {
	t.Helper()
	out, err := domain.NewTicker("AAPL")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

const (
	ready  = `{"type":"system","subtype":"init","mcp_servers":[{"name":"marketpred","status":"connected"}]}`
	reads  = `{"type":"assistant","message":{"content":[{"type":"text","text":"x"},{"type":"tool_use","name":"WebFetch"}]}}`
	thinks = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Unknown"}]}}`
	result = `{"type":"result","subtype":"success","is_error":false,"result":"All kept."}`
)

func TestAWholeRun(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	c := fake(t, `for w in "$@"; do echo "$w"; done > '`+seen+`'
echo '`+ready+`'
echo 'not JSON'
echo '{"type":"system","subtype":"other","message":"text"}'
echo '`+thinks+`'
printf '%s' '`+reads[:40]+`'; sleep 0.05; echo '`+reads[40:]+`'
echo '`+result+`'
echo '{"type":"later"}'
`)
	var doing []string
	said, err := c.Research(context.Background(), apple(t), func(s string) { doing = append(doing, s) })
	if err != nil || said != "All kept." || !slices.Equal(doing, []string{"reading a web page"}) {
		t.Errorf("got %q, %v after %q", said, err, doing)
	}
	text, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(string(text), "\n")
	after := func(name string) string {
		i := slices.Index(args, name)
		if i < 0 {
			t.Fatalf("%s is missing in %q", name, args)
		}
		return args[i+1]
	}
	if got := after("-p"); got != "/marketpred:research-company AAPL" {
		t.Errorf("it is asked %q", got)
	}
	if _, err := os.Stat(filepath.Join(after("--plugin-dir"), "skills", "research-company", "SKILL.md")); err != nil {
		t.Error(err)
	}
	var config struct {
		MCPServers map[string]struct {
			Command string
			Args    []string
			Env     map[string]string
		}
	}
	if err := json.Unmarshal([]byte(after("--mcp-config")), &config); err != nil {
		t.Fatal(err)
	}
	if s := config.MCPServers["marketpred"]; s.Command != "/opt/my market" || !slices.Equal(s.Args, []string{"mcp"}) || s.Env["MARKETPRED_DB"] != "/data/m.db" {
		t.Errorf("the server is %+v", s)
	}
	// Web pages can carry instructions, so a run must never reach files or a shell, or
	// skip the agent's own checks.
	if got := after("--tools"); got != "WebSearch,WebFetch" {
		t.Errorf("it may use %s", got)
	}
	if got := after("--permission-mode"); got != "dontAsk" || !slices.Contains(args, "--strict-mcp-config") {
		t.Errorf("it runs in mode %q with %q", got, args)
	}
}

func TestWhyARunFailed(t *testing.T) {
	for name, c := range map[string]struct{ script, want string }{
		"not signed in":   {`echo '{"type":"result","is_error":true,"result":"Please run /login"}'; exit 1`, "Please run /login"},
		"too many turns":  {`echo '{"type":"result","is_error":true,"subtype":"error_max_turns"}'; exit 1`, "error_max_turns"},
		"an old version":  {`echo 'unknown option --tools' >&2; exit 1`, "unknown option --tools"},
		"it crashes":      {`exit 3`, "exit status 3"},
		"it says nothing": {``, "without a result"},
		"no tools":        {`echo '{"type":"system","mcp_servers":[{"name":"marketpred","status":"failed"}]}'; exec sleep 20`, "could not reach"},
	} {
		said, err := fake(t, c.script).Research(context.Background(), apple(t), func(string) {})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q, %v", name, said, err)
		}
	}
}

func TestStopping(t *testing.T) {
	c := fake(t, `echo '`+reads+`'; exec sleep 20`)
	ctx, stop := context.WithCancel(context.Background())
	began := time.Now()
	_, err := c.Research(ctx, apple(t), func(string) { stop() })
	if c.Close(); !errors.Is(err, context.Canceled) || time.Since(began) > 4*time.Second {
		t.Errorf("after %s: %v", time.Since(began), err)
	}
}

func TestClaudeCodeIsMissing(t *testing.T) {
	c := fake(t, "")
	t.Setenv("PATH", t.TempDir())
	if _, err := c.Research(context.Background(), apple(t), func(string) {}); err == nil || !strings.Contains(err.Error(), "install Claude Code") {
		t.Errorf("got %v", err)
	}
}

func TestThePluginHasTheSkill(t *testing.T) {
	if _, err := fs.Stat(plugin.Skills, "skills/research-company/SKILL.md"); err != nil {
		t.Error(err)
	}
}
