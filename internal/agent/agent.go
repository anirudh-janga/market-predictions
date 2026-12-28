// Package agent has an AI agent research a company in the background.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/unpack"
	"github.com/anirudh-janga/market-predictions/plugin"
)

const (
	limit   = 30 * time.Minute // for one run, because each minute may cost the user money
	goodbye = 5 * time.Second  // to end by itself before it is killed
)

// ClaudeCode runs Claude Code without a window. It uses the account that the user is signed
// in with. The agent reaches the program's data through the MCP server alone.
type ClaudeCode struct {
	dir, market, database string
	running               sync.WaitGroup
}

// NewClaudeCode returns an agent that has not started. The plugin is unpacked in dir. The
// others are the paths of this program, which serves the agent, and of the database.
func NewClaudeCode(dir, market, database string) *ClaudeCode {
	return &ClaudeCode{dir: dir, market: market, database: database}
}

// Close waits until every run has ended. End their contexts first.
func (c *ClaudeCode) Close() { c.running.Wait() }

// Research has the agent research a company, and returns the last thing it said. The
// function is told what the agent is doing, in a few words. Ending the context stops it.
func (c *ClaudeCode) Research(ctx context.Context, t domain.Ticker, watch func(doing string)) (string, error) {
	c.running.Add(1)
	defer c.running.Done()
	program, err := exec.LookPath("claude")
	if err != nil {
		return "", fmt.Errorf("install Claude Code and sign in to it first: %w", err)
	}
	args, err := c.arguments(t)
	if err != nil {
		return "", err
	}
	// An empty directory, so that no project's own instructions or settings are loaded.
	empty, err := os.MkdirTemp("", "market-agent-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(empty) }()
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, problems := &events{watch: watch, giveUp: cancel}, &tail{}
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = empty, out, problems
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = goodbye
	err = cmd.Run()
	return out.outcome(ctx.Err(), err, problems.String())
}

// instructions are for a run that nobody watches. Prices are left to the program and the
// user: the agent sees web pages only as retold by a model, which may change figures.
const instructions = `You run in the background of the market program. Nobody can answer questions or approve anything. ` +
	`You have the marketpred tools, web search and web pages, but no shell, no files and no way to import prices. ` +
	`If prices are missing after refresh_data, or anything else that only the user can give, say in one or two sentences what is missing and end.`

// server is the name that the agent knows this program's tools by.
const server = "marketpred"

func (c *ClaudeCode) arguments(t domain.Ticker) ([]string, error) {
	skills, err := unpack.To(c.dir, "plugin", plugin.Skills)
	if err != nil {
		return nil, fmt.Errorf("unpack the skills: %w", err)
	}
	database, err := filepath.Abs(c.database) // the agent runs in another directory
	if err != nil {
		return nil, err
	}
	config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{server: map[string]any{
		"type": "stdio", "command": c.market, "args": []string{"mcp"},
		"env": map[string]string{"MARKETPRED_DB": database},
	}}})
	if err != nil {
		return nil, err
	}
	const web = "WebSearch,WebFetch"
	return []string{
		"-p", "/marketpred:research-company " + t.String(),
		"--plugin-dir", skills,
		"--append-system-prompt", instructions,
		// Only this program's server, so none of the user's own connections is within reach.
		"--mcp-config", string(config), "--strict-mcp-config",
		"--tools", web,
		"--allowedTools", web + "," + tool("*"),
		"--disallowedTools", tool("import_prices") + "," + tool("import_prices_file"),
		"--permission-mode", "dontAsk", // refuses whatever is not allowed here
		"--no-session-persistence",
		"--output-format", "stream-json", "--verbose",
	}, nil
}

func tool(name string) string { return "mcp__" + server + "__" + name }

// tail keeps the end of what is written to it.
type tail struct{ text []byte }

func (t *tail) Write(p []byte) (int, error) {
	const most = 500
	t.text = append(t.text, p...)
	t.text = t.text[max(len(t.text)-most, 0):]
	return len(p), nil
}

func (t *tail) String() string { return strings.TrimSpace(strings.ToValidUTF8(string(t.text), "")) }

// outcome is what the user should know once the process has ended. The first problem that
// explains the others counts.
func (e *events) outcome(stopped, exit error, problems string) (string, error) {
	switch {
	case e.unreachable:
		return "", errors.New("the agent could not reach the program's tools")
	case e.last != nil && e.last.IsError:
		return "", fmt.Errorf("from Claude Code: %s", e.last.reason())
	case e.last != nil:
		return e.last.Result, nil
	case errors.Is(stopped, context.DeadlineExceeded):
		return "", fmt.Errorf("the agent was stopped after %.0f minutes", limit.Minutes())
	case stopped != nil:
		return "", stopped
	case problems != "":
		return "", fmt.Errorf("from Claude Code: %s", problems)
	case exit != nil:
		return "", fmt.Errorf("run Claude Code: %w", exit)
	}
	return "", errors.New("the agent ended without a result")
}
