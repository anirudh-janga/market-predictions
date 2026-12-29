package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

func TestOpinions(t *testing.T) {
	t.Parallel()
	ctx, clock := context.Background(), newClock()
	s := service(t, open(t), evidence.Report{}, exchange{}, clock)
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	before, err := s.Changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		if added, err := s.AddOpinion(ctx, "exm", "bearish", " Debt\x1b rises.\r\nSales fall. ", "claude-code"); err != nil || added != want {
			t.Errorf("time %d: added = %v, %v", i+1, added, err)
		}
	}
	if _, err := s.AddOpinion(ctx, "EXM", "neutral", "On reflection, no.", "opencode"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Opinions(ctx, "EXM")
	first := app.Opinion{Ticker: "EXM", Made: "2026-06-30", Author: "claude-code", Lean: "bearish", Text: "Debt  rises.\nSales fall.", Current: true}
	if err != nil || len(got) != 2 || got[0].Lean != "neutral" || got[1] != first {
		t.Errorf("got %+v, %v; want the newest first and then %+v", got, err, first)
	}
	if after, err := s.Changes(ctx); err != nil || after.Inputs != before.Inputs {
		t.Errorf("an opinion changed what forecasts use: %v, %v", after, err)
	}
	clock.now = clock.now.AddDate(0, 3, 0)
	if old, err := s.Opinions(ctx, "EXM"); err != nil || old[0].Current {
		t.Errorf("after a quarter: %+v, %v; want an opinion that is out of date", old, err)
	}
	for name, bad := range map[string][4]string{
		"not followed": {"OTHER", "neutral", "x", "a"},
		"the market":   {app.USMarket, "neutral", "x", "a"},
		"other lean":   {"EXM", "buy", "x", "a"},
		"empty":        {"EXM", "neutral", " ", "a"},
		"too long":     {"EXM", "neutral", strings.Repeat("x", 4001), "a"},
		"no author":    {"EXM", "neutral", "x", ""},
	} {
		if _, err := s.AddOpinion(ctx, bad[0], bad[1], bad[2], bad[3]); err == nil {
			t.Errorf("%s: the opinion was kept", name)
		}
	}
}
