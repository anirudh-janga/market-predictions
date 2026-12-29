package app_test

import (
	"archive/zip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/research"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

const factorFile = "Notes.\n\n,Mkt-RF,SMB,HML,RMW,CMA,RF\n199007,0.77,0.60,-0.36,0.21,1.35,0.68\n199008,1,1,1,1,1,1\n\n"

// library serves one file of the French library and nothing else.
func library(t *testing.T, file, text string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/"+file+"_CSV.zip", func(w http.ResponseWriter, _ *http.Request) {
		z := zip.NewWriter(w)
		f, err := z.Create(file + ".csv")
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err == nil {
			err = z.Close()
		}
		if err != nil {
			t.Error(err)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func open(t *testing.T) *store.Store {
	t.Helper()
	return openAt(t, filepath.Join(t.TempDir(), "test.db"))
}

func openAt(t *testing.T, path string) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestRefreshKeepsWhatWorkedAndNamesWhatFailed(t *testing.T) {
	ctx, db := context.Background(), open(t)
	today := domain.MonthOf(2026, time.December).End()
	srv := library(t, "F-F_Research_Data_Factors", factorFile)
	down := app.NewDataset("down", func(context.Context) (map[timeline.Name][]timeline.Observation, error) {
		return nil, errors.New("no answer")
	})
	datasets := append(research.Datasets(srv.Client(), srv.URL), down)

	first, err := app.RefreshSeries(ctx, db, today, datasets)
	if err != nil {
		t.Fatal(err)
	}
	added, failures := 0, 0
	for _, r := range first {
		added += r.Added
		if r.Error != "" {
			failures++
		}
	}
	if added == 0 || failures != 1 {
		t.Errorf("added %d figures with %d failures, want some and 1", added, failures)
	}
	if _, err := db.Series(ctx, series.MarketExcess); err != nil {
		t.Error(err)
	}

	second, err := app.RefreshSeries(ctx, db, today, datasets)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range second {
		if r.Added != 0 {
			t.Errorf("%s: a repeated refresh added %d figures", r.Dataset, r.Added)
		}
	}
}

func TestRefreshFailsWhenNothingWorked(t *testing.T) {
	srv := library(t, "unknown", "")
	_, err := app.RefreshSeries(context.Background(), open(t), domain.MonthOf(2026, time.December).End(),
		research.Datasets(srv.Client(), srv.URL))
	if err == nil {
		t.Error("a refresh that stored nothing reported success")
	}
}
