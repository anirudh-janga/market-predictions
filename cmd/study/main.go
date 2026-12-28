// Command study runs the registered studies. It is a tool for developers of this
// repository; its results are saved in the source tree and ship inside the market program.
//
//	go run ./cmd/study refresh   # download the data
//	go run ./cmd/study develop   # score the development window
//	go run ./cmd/study confirm   # score the holdout, once
//	go run ./cmd/study -results internal/evidence/volatility.json volatility   # the model registered later
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/research"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/uv"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "study:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	database := flag.String("db", "research.db", "database of research data")
	results := flag.String("results", "internal/evidence/results.json", "file of results")
	flag.Parse()
	if flag.NArg() != 1 {
		return fmt.Errorf("give options first, then one of refresh, develop, confirm or volatility")
	}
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
	case "volatility":
		return volatility(ctx, db, *results)
	default:
		return fmt.Errorf("say refresh, develop, confirm or volatility")
	}
}

func refresh(ctx context.Context, db *store.Store) error {
	client := &http.Client{Timeout: time.Minute}
	done, err := app.RefreshSeries(ctx, db, domain.DateOf(time.Now()), research.Datasets(client, french.DefaultURL, shiller.DefaultURL))
	for _, r := range done {
		fmt.Printf("%-32s %6d new  %s\n", r.Dataset, r.Added, r.Error)
	}
	return err
}

// develop refuses to replace results that include the holdout: changing a model after
// seeing them is what the registration forbids.
func develop(ctx context.Context, db *store.Store, path string) error {
	old, err := read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err // it may include a holdout that cannot be read
	}
	if old.HoldoutRun() {
		return fmt.Errorf("%s already includes the holdout", path)
	}
	report, err := evidence.Develop(ctx, db)
	if err != nil {
		return err
	}
	return write(path, report)
}

// volatility runs the model registered on 2026-12-23. The first results are final, so they
// are only read, and never written.
func volatility(ctx context.Context, db *store.Store, path string) error {
	old, err := read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if old.HoldoutRun() {
		return fmt.Errorf("%s already includes the holdout", path)
	}
	first, err := evidence.First()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	dir, python := filepath.Join(cache, "marketpred"), os.Getenv("MARKETPRED_PYTHON")
	installer := uv.New(&http.Client{Timeout: 10 * time.Minute}, dir, uv.Published(runtime.GOOS, runtime.GOARCH))
	client := compute.NewClient(compute.Python(dir, python, installer), compute.Installed(python, installer))
	defer client.Close()
	forecast := func(ctx context.Context, returns []float64, months []int) ([]float64, bool, error) {
		v, err := client.Volatility(ctx, compute.VolatilityInput{Returns: returns, Months: months})
		return v.Expected, v.Fitted, err
	}
	report, err := evidence.DevelopVolatility(ctx, db, forecast, first)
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

// write replaces the file in one step, so that an interruption cannot lose the results.
func write(path string, r evidence.Report) error {
	old, err := read(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, f := range old.Findings {
		if _, ok := r.Find(f.Model, domain.OneYear); !ok {
			return fmt.Errorf("%s holds results of another study, such as %s; name another file", path, f.Model)
		}
	}
	f, err := os.CreateTemp(filepath.Dir(path), "results-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // does nothing once renamed
	if err := errors.Join(r.Write(f), f.Chmod(0o644), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
