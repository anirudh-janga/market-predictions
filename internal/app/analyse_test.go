package app_test

import (
	"context"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/store"
)

// ready returns a service that follows Example Corp and has all its data.
func ready(t *testing.T, db *store.Store, found evidence.Report, c *clock) *app.Service {
	t.Helper()
	ctx := context.Background()
	s := service(t, db, found, exchange{}, c)
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

func analyse(t *testing.T, s *app.Service) app.Analysis {
	t.Helper()
	a, err := s.Analyse(context.Background(), "EXM")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAnalysis(t *testing.T) {
	t.Parallel()
	db := openWithResearch(t)
	failed := evidence.Report{} // nothing tested, so nothing supported
	a := analyse(t, ready(t, db, failed, newClock()))
	if a.Notice != app.Notice || len(a.Outlooks) != 3 || len(a.Reasons) != 4 || len(a.FairValue.Estimates) != 2 {
		t.Errorf("incomplete analysis: %+v", a)
	}
	if a.Lean.Supported != 0 || a.Lean.Suggested == 0 {
		t.Errorf("lean = %+v; want none supported and some suggested", a.Lean)
	}
	for _, r := range a.Reasons {
		if r.Grade != "-" {
			t.Errorf("%s is graded %s without a test", r.Model, r.Grade)
		}
	}
	kept, err := db.Forecasts(context.Background())
	if err != nil || len(kept) != 3 || kept[0].Return() != a.Outlooks[0].Return {
		t.Errorf("kept %v, %v; want the three forecasts shown", kept, err)
	}
}

func TestEvidenceChangesTheForecast(t *testing.T) {
	t.Parallel()
	proven := evidence.Report{}
	for _, h := range domain.Horizons() {
		proven.Findings = append(proven.Findings, evidence.Finding{
			Model: "value", Years: h.Years(),
			Development: evidence.Development{RSquared: 0.1, HolmPValue: 0.01},
			Holdout:     &evidence.Holdout{Blocks: 9, RSquared: 0.1, PValue: 0.01, Coverage: 0.8},
		})
	}
	plain := analyse(t, ready(t, openWithResearch(t), evidence.Report{}, newClock()))
	moved := analyse(t, ready(t, openWithResearch(t), proven, newClock()))
	if moved.Lean.Supported == 0 || moved.Outlooks[0].Return == plain.Outlooks[0].Return {
		t.Errorf("a supported model did not move the forecast: %+v", moved.Lean)
	}
}

func TestAnalysisNeedsData(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, open(t), evidence.Report{}, exchange{}, newClock())
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Analyse(ctx, "EXM"); err == nil {
		t.Error("a company was analysed without research data")
	}
}
