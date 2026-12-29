package compute_test

import (
	"context"
	"os/exec"
	"slices"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/compute"
)

func answering(t *testing.T, line string) *compute.Pretrained {
	t.Helper()
	command := func(context.Context) (*exec.Cmd, error) {
		return exec.Command("sh", "-c", `read -r request; echo '`+line+`'`), nil
	}
	p := compute.NewPretrained(command, func() bool { return true })
	t.Cleanup(p.Close)
	return p
}

func TestSumsOfEachPast(t *testing.T) {
	p := answering(t, `{"id": 1, "output": {"medians": [3.5, 4]}}`)
	got, err := p.SumAhead(context.Background(), [][]float64{{1, 1}, {1, 2}}, 3)
	if err != nil || !slices.Equal(got, []float64{3.5, 4}) {
		t.Errorf("got %v, %v", got, err)
	}
	if p.State() != compute.Ready {
		t.Errorf("state %v, want ready", p.State())
	}
}

func TestAnAnswerForOtherPastsIsRefused(t *testing.T) {
	p := answering(t, `{"id": 1, "output": {"medians": [3.5]}}`)
	if got, err := p.SumAhead(context.Background(), [][]float64{{1, 1}, {1, 2}}, 3); err == nil {
		t.Errorf("got %v, want an error", got)
	}
}
