package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// agentFunc is an agent that does what the function does.
type agentFunc func(ctx context.Context) (string, error)

func (f agentFunc) Research(ctx context.Context, _ domain.Ticker, watch func(string)) (string, error) {
	watch("working")
	return f(ctx)
}

func TestResearchMustLeaveAnOpinion(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, open(t), evidence.Report{}, exchange{}, newClock())
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	concludes := func(ctx context.Context) (string, error) {
		_, err := s.AddOpinion(ctx, "EXM", "neutral", "Nothing stands out.", "claude-code")
		return "done", err
	}
	for name, c := range map[string]struct {
		ticker string
		agent  agentFunc
		want   string // part of the error; empty for none
	}{
		"concludes":    {"exm", concludes, ""},
		"says why not": {"EXM", func(context.Context) (string, error) { return "Prices are missing.", nil }, "Prices are missing."},
		"fails":        {"EXM", func(context.Context) (string, error) { return "", errors.New("not signed in") }, "not signed in"},
		"not followed": {"OTHER", concludes, "OTHER"},
	} {
		told := ""
		err := app.NewResearcher(s, c.agent).Research(ctx, c.ticker, func(doing string) { told = doing })
		if c.want == "" && (err != nil || told != "working") {
			t.Errorf("%s: %v, told %q", name, err, told)
		}
		if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: %v; want %q", name, err, c.want)
		}
	}
}
