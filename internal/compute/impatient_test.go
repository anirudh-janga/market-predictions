package compute_test

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/compute"
)

// The worker answers only once a file exists, as after a download.
func TestALateModelHoldsUpNobodyAndAnswersLater(t *testing.T) {
	ready := filepath.Join(t.TempDir(), "ready")
	script := `n=0; while read -r request; do n=$((n+1)); while [ ! -e "$0" ]; do sleep 0.01; done
		echo "{\"id\": $n, \"output\": {\"medians\": [3]}}"; done`
	model := compute.NewPretrained(func(context.Context) (*exec.Cmd, error) {
		return exec.Command("sh", "-c", script, ready), nil
	}, func() bool { return true })
	t.Cleanup(model.Close)
	ask := func(limit time.Duration, i *compute.Impatient) ([]float64, error) {
		ctx, cancel := context.WithTimeout(context.Background(), limit)
		defer cancel()
		return i.SumAhead(ctx, [][]float64{{1}}, 3)
	}
	i := compute.NewImpatient(model, 50*time.Millisecond)
	for range 3 {
		if _, err := ask(10*time.Second, i); !errors.Is(err, compute.ErrLate) {
			t.Fatalf("got %v, want ErrLate", err)
		}
	}
	if err := exec.Command("touch", ready).Run(); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); time.Since(start) < 10*time.Second; time.Sleep(10 * time.Millisecond) {
		if got, err := ask(10*time.Second, i); err == nil {
			if !slices.Equal(got, []float64{3}) {
				t.Errorf("got %v, want 3", got)
			}
			return
		}
	}
	t.Error("the model never answered")
}
