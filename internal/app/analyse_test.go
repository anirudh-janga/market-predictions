package app_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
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
	if a.Notice != app.Notice || len(a.Outlooks) != 2 || len(a.FairValue.Estimates) != 2 {
		t.Errorf("incomplete analysis: %+v", a)
	}
	if !strings.Contains(a.Direction, "No model") {
		t.Errorf("direction = %q; no model can tell it", a.Direction)
	}
	if len(a.Caveats) == 0 {
		t.Error("the caveats that the registration requires are missing")
	}
	kept, err := db.Forecasts(context.Background())
	if err != nil || len(kept) != 2 || kept[0].Horizon().Total(kept[0].Return()) != a.Outlooks[0].Return {
		t.Errorf("kept %v, %v; want the two forecasts shown", kept, err)
	}
}

func TestSecondForecastOfTheDaySaysItIsNotKept(t *testing.T) {
	t.Parallel()
	s := ready(t, openWithResearch(t), evidence.Report{}, newClock())
	if first, second := analyse(t, s), analyse(t, s); first.Record == second.Record {
		t.Errorf("both say %q", first.Record)
	}
}

// A model that seems to predict returns must not reach a forecast by way of the report alone.
func TestOnlyModelsOfVolatilityReachAForecast(t *testing.T) {
	t.Parallel()
	proven := evidence.Report{Findings: []evidence.Finding{{
		Model: "value", Months: domain.OneQuarter.Months(),
		Development: evidence.Development{RSquared: 0.1, HolmPValue: 0.01},
		Holdout:     &evidence.Holdout{Blocks: 9, RSquared: 0.1, PValue: 0.01, Coverage: 0.8},
	}}}
	plain := analyse(t, ready(t, openWithResearch(t), evidence.Report{}, newClock()))
	if got := analyse(t, ready(t, openWithResearch(t), proven, newClock())); !reflect.DeepEqual(got.Outlooks[1], plain.Outlooks[1]) {
		t.Errorf("the forecast is %+v, want %+v", got.Outlooks[1], plain.Outlooks[1])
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

func TestAnalysisWithoutPricesAdvisesToImportThem(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, openWithResearch(t), evidence.Report{}, exchange{down: true}, newClock())
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Analyse(ctx, "EXM"); !errors.Is(err, domain.ErrNotFound) || !strings.Contains(err.Error(), "import a price file") {
		t.Errorf("got %v; want advice to import a price file", err)
	}
}
