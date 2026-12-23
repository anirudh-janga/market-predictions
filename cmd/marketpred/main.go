// Command marketpred forecasts long-term company value, with the evidence.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/anirudh-janga/market-predictions/internal/agents"
	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/cli"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/mcpserver"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/quotes"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "marketpred:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	context.AfterFunc(ctx, stop) // a second interrupt ends the program at once

	var p program
	defer p.close()
	open := func(ctx context.Context) (cli.Service, error) { return p.open(ctx) }
	screen := p.interactive()
	root := cli.New(open, screen, p.serveAgents())
	if atTerminal() { // elsewhere, such as in a script, no command gives help
		root.RunE = screen.RunE
	}
	return root.ExecuteContext(ctx)
}

// program opens the database when a command first needs it.
type program struct {
	db     *store.Store
	worker *compute.Client
}

func (p *program) open(ctx context.Context) (*app.Service, error) {
	path, err := databasePath()
	if err != nil {
		return nil, err
	}
	p.db, err = store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	// The interpreter is found, and the scripts unpacked, when a calculation first needs them.
	p.worker = compute.NewClient(compute.Python(filepath.Dir(path), os.Getenv("MARKETPRED_PYTHON")))
	return newService(p.db, p.worker)
}

// lookEvery is how often the interface looks for results that agents have stored.
const lookEvery = 3 * time.Second

// interactive is the command that opens the terminal interface.
func (p *program) interactive() *cobra.Command {
	return &cobra.Command{
		Use: "tui", Short: "Open the terminal interface; the same as giving no command at a terminal", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !atTerminal() {
				return errors.New("the interface needs a terminal; see marketpred --help for commands that do not")
			}
			service, err := p.open(cmd.Context())
			if err != nil {
				return err
			}
			launcher, err := newLauncher()
			if err != nil {
				return err
			}
			ctx, cancel := context.WithCancel(cmd.Context())
			defer cancel() // stops a use case that is still running when the user quits
			_, err = tea.NewProgram(tui.New(ctx, service, launcher, lookEvery), tea.WithContext(ctx)).Run()
			return err
		},
	}
}

// newLauncher returns a launcher whose agents use this very program and the same database.
func newLauncher() (*agents.Launcher, error) {
	path, err := databasePath()
	if err != nil {
		return nil, err
	}
	if path, err = filepath.Abs(path); err != nil { // the agent may run in another directory
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return agents.NewLauncher(filepath.Dir(path), self, path, os.Getenv), nil
}

func atTerminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

// serveAgents is the command that AI agents start.
func (p *program) serveAgents() *cobra.Command {
	return &cobra.Command{
		Use: "mcp", Short: "Serve AI agents over the Model Context Protocol, on standard input and output", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := p.open(cmd.Context())
			if err != nil {
				return err
			}
			return mcpserver.New(cmd.Context(), service, version()).Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
}

// version is the module version that Go recorded in the program.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}

func (p *program) close() {
	if p.worker != nil {
		p.worker.Close()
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

func newService(db *store.Store, worker *compute.Client) (*app.Service, error) {
	version, err := compute.Version()
	if err != nil {
		return nil, err
	}
	found, err := evidence.Published()
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: time.Minute}
	return app.NewService(db,
		// The contact is the user's choice. It is sent to the SEC alone and never stored.
		sec.NewClient(client, sec.DefaultDataURL, sec.DefaultListURL, os.Getenv("MARKETPRED_SEC_CONTACT")),
		quotes.NewNasdaq(client, quotes.DefaultNasdaqURL),
		app.Worker{Calculator: worker, Version: version},
		app.ResearchData(client, french.DefaultURL, shiller.DefaultURL),
		found, time.Now), nil
}
