// Command study runs the registered studies. It is a tool for developers of this
// repository; its results are saved in the source tree and ship inside marketpred.
//
//	go run ./cmd/study refresh   # download the data
//	go run ./cmd/study develop   # score the development window
//	go run ./cmd/study confirm   # score the holdout, once
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "study:", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	database := flag.String("db", "research.db", "database of research data")
	results := flag.String("results", "internal/evidence/results.json", "file of results")
	flag.Parse()
	db, err := store.Open(ctx, *database)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	switch flag.Arg(0) {
	case "refresh":
		return refresh(ctx, db)
	case "develop":
		return develop(ctx, db, *results)
	case "confirm":
		return confirm(ctx, db, *results)
	default:
		return fmt.Errorf("say refresh, develop or confirm")
	}
}

func refresh(ctx context.Context, db *store.Store) error {
	client := &http.Client{Timeout: time.Minute}
	done, err := app.RefreshSeries(ctx, db, domain.DateOf(time.Now()), app.ResearchData(client, french.DefaultURL, shiller.DefaultURL))
	for _, r := range done {
		fmt.Printf("%-32s %6d new  %s\n", r.Dataset, r.Added, r.Error)
	}
	return err
}

// develop refuses to replace results that include the holdout: changing a model after
// seeing them is what the registration forbids.
func develop(ctx context.Context, db *store.Store, path string) error {
	if old, err := read(path); err == nil && old.HoldoutRun() {
		return fmt.Errorf("%s already includes the holdout", path)
	}
	report, err := evidence.Develop(ctx, db)
	if err != nil {
		return err
	}
	return write(path, report)
}

// confirm saves the holdout over the development results, which makes a second run fail.
func confirm(ctx context.Context, db *store.Store, path string) error {
	development, err := read(path)
	if err != nil {
		return err
	}
	report, err := evidence.Confirm(ctx, db, development)
	if err != nil {
		return err
	}
	return write(path, report)
}

func read(path string) (evidence.Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return evidence.Report{}, err
	}
	defer func() { _ = f.Close() }()
	return evidence.Read(f)
}

func write(path string, r evidence.Report) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := r.Write(f); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
