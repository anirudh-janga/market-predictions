// Command marketpred forecasts long-term company value, with the evidence.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/cli"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/quotes"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/store"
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
	return cli.New(func(ctx context.Context) (cli.Service, error) { return p.open(ctx) }).ExecuteContext(ctx)
}

// program opens the database when a command first needs it.
type program struct{ db *store.Store }

func (p *program) open(ctx context.Context) (*app.Service, error) {
	path, err := databasePath()
	if err != nil {
		return nil, err
	}
	p.db, err = store.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	return newService(p.db)
}

func (p *program) close() {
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

func newService(db *store.Store) (*app.Service, error) {
	found, err := evidence.Published()
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: time.Minute}
	return app.NewService(db,
		// The contact is the user's choice. It is sent to the SEC alone and never stored.
		sec.NewClient(client, sec.DefaultDataURL, sec.DefaultListURL, os.Getenv("MARKETPRED_SEC_CONTACT")),
		quotes.NewNasdaq(client, quotes.DefaultNasdaqURL),
		app.ResearchData(client, french.DefaultURL, shiller.DefaultURL),
		found, time.Now), nil
}
