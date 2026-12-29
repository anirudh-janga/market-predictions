// Command market forecasts long-term company value, with the evidence. People use its
// terminal interface, and AI agents the tools of its MCP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/anirudh-janga/market-predictions/internal/agent"
	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/mcpserver"
	"github.com/anirudh-janga/market-predictions/internal/research"
	"github.com/anirudh-janga/market-predictions/internal/secret"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/quotes"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/tui"
	"github.com/anirudh-janga/market-predictions/internal/uv"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "market:", err)
		os.Exit(1)
	}
}

const usage = app.Notice + `

market        Open the terminal interface. Everything is done there.
market mcp    Serve AI agents over the Model Context Protocol. Agents start this themselves.
`

func run(args []string, out io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	context.AfterFunc(ctx, stop) // a second interrupt ends the program at once

	var p program
	defer p.close()
	switch command := strings.Join(args, " "); command {
	case "":
		return p.interactive(ctx)
	case "mcp":
		return p.serveAgents(ctx)
	case "help", "-h", "--help":
		_, err := io.WriteString(out, usage)
		return err
	default:
		return fmt.Errorf("there is no command %q: run market alone, and do everything in its interface", command)
	}
}

// program holds what a front end opened. Asking for help opens nothing.
type program struct {
	db     *store.Store
	worker *compute.Client
	expert *compute.Pretrained
	path   string // of the database
	agent  *agent.ClaudeCode
}

func (p *program) open(ctx context.Context) (*app.Service, error) {
	path, err := databasePath()
	if err != nil {
		return nil, err
	}
	p.path = path
	p.db, err = store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	// The interpreter is found, and the scripts unpacked, when a calculation first needs them.
	python := os.Getenv("MARKETPRED_PYTHON")
	installer := uv.New(&http.Client{Timeout: 10 * time.Minute}, filepath.Dir(path), uv.Published(runtime.GOOS, runtime.GOARCH))
	p.worker = compute.NewClient(compute.Python(filepath.Dir(path), python, installer), compute.Installed(python, installer))
	p.expert = compute.NewPretrained(compute.PretrainedPython(filepath.Dir(path), installer), installer.Available)
	return newService(p.db, p.worker, p.expert, secret.NewFile(filepath.Join(filepath.Dir(path), "tiingo-token")))
}

// often is how often the interface looks for results of agents, and tries again what it could
// not download.
var often = tui.Every{Look: time.Second, Retry: time.Hour}

// interactive opens the terminal interface.
func (p *program) interactive(ctx context.Context) error {
	if !atTerminal() {
		return errors.New("the interface needs a terminal")
	}
	service, err := p.open(ctx)
	if err != nil {
		return err
	}
	itself, err := os.Executable()
	if err != nil {
		return err
	}
	p.agent = agent.NewClaudeCode(filepath.Dir(p.path), itself, p.path)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // stops a use case or an agent that is still running when the user quits
	_, err = tea.NewProgram(tui.New(ctx, service, app.NewResearcher(service, p.agent), often), tea.WithContext(ctx)).Run()
	return err
}

// serveAgents answers the AI agent that started this process.
func (p *program) serveAgents(ctx context.Context) error {
	service, err := p.open(ctx)
	if err != nil {
		return err
	}
	return mcpserver.New(ctx, service, version()).Run(ctx, &mcp.StdioTransport{})
}

func atTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

// version is the module version that Go recorded in the program.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}

func (p *program) close() {
	if p.agent != nil {
		p.agent.Close() // none may go on unseen, as it can cost money
	}
	if p.worker != nil {
		p.worker.Close()
	}
	if p.expert != nil {
		p.expert.Close()
	}
	if p.db != nil {
		_ = p.db.Close()
	}
}

// databasePath is MARKETPRED_DB, or a file in the user's configuration directory.
func databasePath() (string, error) {
	if path := os.Getenv("MARKETPRED_DB"); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("set MARKETPRED_DB to say where data is kept: %w", err)
	}
	dir = filepath.Join(dir, "marketpred")
	return filepath.Join(dir, "marketpred.db"), os.MkdirAll(dir, 0o700)
}

// patience is how long a forecast waits for Chronos-3: enough to load it, not to download it.
const patience = 30 * time.Second

func newService(db *store.Store, worker *compute.Client, expert *compute.Pretrained, token quotes.Keeper) (*app.Service, error) {
	version, err := compute.Version()
	if err != nil {
		return nil, err
	}
	found, err := evidence.Published()
	if err != nil {
		return nil, err
	}
	blends, err := evidence.PublishedBlend()
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: time.Minute}
	return app.NewService(db,
		// The contact is the user's choice. It is sent to the SEC alone and never stored.
		sec.NewClient(client, sec.DefaultDataURL, sec.DefaultListURL, os.Getenv("MARKETPRED_SEC_CONTACT")),
		quotes.NewTiingo(client, quotes.DefaultTiingoURL, token),
		app.Worker{Calculator: worker, Version: version},
		app.Expert{Summer: compute.NewImpatient(expert, patience), Tested: blends},
		research.Datasets(client, french.DefaultURL),
		found, time.Now), nil
}
