package app_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

func TestReviewJudgesOnlyWhatIsDue(t *testing.T) {
	t.Parallel()
	ctx, db, c := context.Background(), openWithResearch(t), newClock()
	s := ready(t, db, evidence.Report{}, c)
	a := analyse(t, s)
	before, err := s.Review(ctx)
	if err != nil || before.Waiting != 2 || before.Judged != 0 {
		t.Fatalf("before: %+v, %v", before, err)
	}
	c.now = c.now.AddDate(0, 1, 0)
	if early, err := s.Review(ctx); err != nil || early.Waiting != 2 {
		t.Errorf("judged before the price of the due day arrived: %+v, %v", early, err)
	}
	crash := "date,close\n2026-07-30,1\n"
	if _, err := s.ImportPrices(ctx, a.Company.Ticker, strings.NewReader(crash)); err != nil {
		t.Fatal(err)
	}
	after, err := s.Review(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Waiting != 1 || after.Judged != 1 || after.Inside != 0 {
		t.Errorf("after a crash: %+v; want one forecast judged, and wrong", after)
	}
	c.now = c.now.AddDate(5, 0, 0)
	if late, err := s.Review(ctx); err != nil || late.NoPrice != 1 || late.Judged != 1 {
		t.Errorf("years after the last price: %+v, %v; want one forecast due without a price", late, err)
	}
	if len(after.Scores) != 1 || after.Scores[0].Judged != 1 || after.Scores[0].Method != "past-average" || after.Scores[0].Score != after.Scores[0].PlainScore {
		t.Errorf("scores = %+v; want one, equal to the plain average that made it", after.Scores)
	}
	if after.Gained != 0 || len(after.Scores[0].Chances) != 3 {
		t.Errorf("after a crash: %d gained, chances %+v; want none, and three chances", after.Gained, after.Scores[0].Chances)
	}
	r := after.Items[0]
	if got, want := after.Scores[0].Chances[0].Said, r.Outlook.Gains; got-want > 1e-9 || want-got > 1e-9 {
		t.Errorf("the chance of a gain is scored as %v, but %v was saved", got, want)
	}
	if want := 1/a.Price - 1; r.Growth == nil || *r.Growth-want > 1e-9 || want-*r.Growth > 1e-9 {
		t.Errorf("growth = %v, want %v", r.Growth, want)
	}
}

func TestReviewSettlesOpinions(t *testing.T) {
	t.Parallel()
	ctx, db, c := context.Background(), openWithResearch(t), newClock()
	s := ready(t, db, evidence.Report{}, c)
	if _, err := s.AddOpinion(ctx, "EXM", "bearish", "Debt rises.", "claude-code"); err != nil {
		t.Fatal(err)
	}
	c.now = c.now.AddDate(0, 3, 0)
	if _, err := s.ImportPrices(ctx, "EXM", strings.NewReader("date,close\n2026-09-30,1\n")); err != nil {
		t.Fatal(err)
	}
	r, err := s.Review(ctx)
	if err != nil || len(r.Views) != 3 {
		t.Fatalf("got %+v, %v; want one row for each lean", r.Views, err)
	}
	if v := r.Views[2]; v.Lean != "bearish" || v.Judged != 1 || v.Gained == nil || *v.Gained != 0 || *v.Growth >= 0 {
		t.Errorf("after a crash: %+v; want one bearish opinion judged, and no gain", v)
	}
}

func TestCompareNamesFailures(t *testing.T) {
	t.Parallel()
	s := ready(t, openWithResearch(t), evidence.Report{}, newClock())
	got, err := s.Compare(context.Background(), "EXM", "NONE", "not a ticker")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Companies) != 1 || len(got.Failed) != 2 || !strings.Contains(got.Basis, "no model has shown skill") {
		t.Errorf("got %+v", got)
	}
	all, err := s.Compare(context.Background())
	if err != nil || len(all.Companies) != 1 {
		t.Errorf("comparing all followed: %+v, %v", all, err)
	}
}

func TestEvidenceSaysWhatPassedAndWhatFailed(t *testing.T) {
	t.Parallel()
	published, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	e := service(t, open(t), published, exchange{}, newClock()).Evidence()
	if e.Tested != 30 || e.Supported != 4 || len(e.Findings) != 30 || !strings.Contains(e.Summary, "not which way") {
		t.Errorf("tested %d, supported %d, summary %q", e.Tested, e.Supported, e.Summary)
	}
}

func TestPreviewKeepsNothing(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), ready(t, openWithResearch(t), evidence.Report{}, newClock())
	seen, err := s.Preview(ctx)
	if err != nil || len(seen.Companies) != 1 {
		t.Fatalf("got %+v, %v", seen, err)
	}
	if r, err := s.Review(ctx); err != nil || r.Waiting != 0 {
		t.Errorf("a preview kept %d forecasts, %v", r.Waiting, err)
	}
	kept, err := s.Compare(ctx)
	if err != nil || !reflect.DeepEqual(kept.Companies[0].Outlooks[0], seen.Companies[0].Outlooks[0]) {
		t.Errorf("the preview shows another forecast than the one kept: %v", err)
	}
	if r, err := s.Review(ctx); err != nil || r.Waiting != 2 {
		t.Errorf("%d forecasts kept, %v; want 2", r.Waiting, err)
	}
}
