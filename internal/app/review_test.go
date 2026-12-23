package app_test

import (
	"context"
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
	if err != nil || before.Waiting != 3 || before.Judged != 0 {
		t.Fatalf("before: %+v, %v", before, err)
	}
	c.now = c.now.AddDate(1, 0, 0)
	if early, err := s.Review(ctx); err != nil || early.Waiting != 3 {
		t.Errorf("judged before the price of the due day arrived: %+v, %v", early, err)
	}
	crash := "date,close\n2027-06-30,1\n"
	if _, err := s.ImportPrices(ctx, a.Company.Ticker, strings.NewReader(crash)); err != nil {
		t.Fatal(err)
	}
	after, err := s.Review(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after.Waiting != 2 || after.Judged != 1 || after.Inside != 0 {
		t.Errorf("after a crash: %+v; want one forecast judged, and wrong", after)
	}
	c.now = c.now.AddDate(5, 0, 0)
	if late, err := s.Review(ctx); err != nil || late.NoPrice != 2 || late.Judged != 1 {
		t.Errorf("years after the last price: %+v, %v; want two forecasts due without a price", late, err)
	}
	r := after.Items[0]
	if want := 1/a.Price - 1; r.Growth == nil || *r.Growth-want > 1e-9 || want-*r.Growth > 1e-9 {
		t.Errorf("growth = %v, want %v", r.Growth, want)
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

func TestEvidenceCountsFailures(t *testing.T) {
	t.Parallel()
	published, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	e := service(t, open(t), published, exchange{}, newClock()).Evidence()
	if e.Tested != 48 || e.Supported != 0 || len(e.Findings) != 48 || !strings.Contains(e.Summary, "chaos theory") {
		t.Errorf("tested %d, supported %d, summary %q", e.Tested, e.Supported, e.Summary)
	}
}
