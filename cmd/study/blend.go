package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"slices"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/compute"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/study"
	"github.com/anirudh-janga/market-predictions/internal/uv"
)

// askChronos stores what Chronos-3 says about every month and asset of the volatility study.
// The model is kept in the directory given.
func askChronos(ctx context.Context, db *store.Store, dir string) error {
	installer := uv.New(&http.Client{Timeout: 10 * time.Minute}, dir, uv.Published(runtime.GOOS, runtime.GOARCH))
	model := compute.NewPretrained(compute.PretrainedPython(dir, installer), installer.Available)
	defer model.Close()
	for _, h := range domain.Horizons() {
		said, err := study.AskPretrained(ctx, db, model, h)
		if err != nil {
			return err
		}
		added := 0
		for _, a := range said {
			n, err := db.SaveObservations(ctx, a.Name, a.Observations, domain.DateOf(time.Now()))
			if err != nil {
				return err
			}
			added += n
		}
		fmt.Printf("%s: %d new\n", h, added)
	}
	return nil
}

func developBlend(ctx context.Context, db *store.Store, path string) error {
	old, err := readBlend(path)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(old, func(b evidence.Blend) bool { return b.Holdout != nil }) {
		return fmt.Errorf("%s already includes the holdout", path)
	}
	found, err := evidence.DevelopBlend(ctx, db)
	if err != nil {
		return err
	}
	return writeBlend(path, found)
}

// confirmBlend saves the holdout over the development results, which makes a second run fail.
func confirmBlend(ctx context.Context, db *store.Store, path string) error {
	developed, err := readBlend(path)
	if err != nil {
		return err
	}
	found, err := evidence.ConfirmBlend(ctx, db, developed)
	if err != nil {
		return err
	}
	return writeBlend(path, found)
}

func readBlend(path string) ([]evidence.Blend, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return evidence.ReadBlend(f)
}

func writeBlend(path string, found []evidence.Blend) error {
	text, err := json.MarshalIndent(found, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(text, '\n'), 0o644)
}
