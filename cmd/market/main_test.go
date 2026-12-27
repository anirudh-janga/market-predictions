package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

func TestOnlyTheInterfaceAndTheServerCanBeStarted(t *testing.T) {
	database := filepath.Join(t.TempDir(), "m.db")
	t.Setenv("MARKETPRED_DB", database)
	var out strings.Builder
	if err := run([]string{"--help"}, &out); err != nil || !strings.HasPrefix(out.String(), app.Notice) {
		t.Errorf("help: %v, %.80q", err, out.String())
	}
	for _, args := range [][]string{{"refresh"}, {"follow", "AAPL"}, {"tui"}, {"mcp", "x"}} {
		if err := run(args, &out); err == nil || !strings.Contains(err.Error(), "run market alone") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if _, err := os.Stat(database); err == nil {
		t.Error("a database was created")
	}
}
