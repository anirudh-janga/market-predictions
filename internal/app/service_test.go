package app_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
	"github.com/anirudh-janga/market-predictions/internal/store"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

var lastYear = domain.MonthOf(2025, time.December)

// registry knows Example Corp, number 42.
type registry struct{}

func (registry) Find(context.Context, domain.Ticker) (domain.CIK, error) {
	return domain.CIK{}, sec.ErrNeedsContact
}

func (registry) Company(_ context.Context, cik domain.CIK) (sec.Company, error) {
	t, err := domain.NewTicker("EXM")
	return sec.NewCompany(cik, "Example Corp", t), err
}

func (registry) Accounts(context.Context, domain.CIK) (map[series.Item][]timeline.Observation, error) {
	yearly := func(x float64) ([]timeline.Observation, error) {
		return months(lastYear.Add(-120), lastYear, 12, 2, func() float64 { return x })
	}
	out := map[series.Item][]timeline.Observation{}
	for item, x := range map[series.Item]float64{series.Equity: 500, series.Assets: 1000, series.NetIncome: 60, series.Operating: 80} {
		obs, err := yearly(x)
		if err != nil {
			return nil, err
		}
		out[item] = obs
	}
	shares, err := months(lastYear.Add(-120), lastYear.Add(3), 3, 1, func() float64 { return 10 })
	out[series.Shares] = shares
	return out, err
}

// months returns an observation every step months, public lag months later.
func months(first, last domain.Month, step, lag int, value func() float64) ([]timeline.Observation, error) {
	var out []timeline.Observation
	for m := first; m.Sub(last) <= 0; m = m.Add(step) {
		o, err := timeline.Observe(m, value(), m.Add(lag).End())
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

// exchange has twelve years of month-end prices, or is down.
type exchange struct{ down bool }

func (exchange) Needs() string                           { return "an account" }
func (exchange) Authorize(context.Context, string) error { return nil }

func (e exchange) Fetch(_ context.Context, _ domain.Ticker, first, last domain.Date) ([]domain.Quote, error) {
	if e.down {
		return nil, errors.New("no answer")
	}
	rng := rand.New(rand.NewPCG(3, 3))
	var out []domain.Quote
	usd := 80.0
	for m := first.Month(); m.Sub(last.Month()) <= 0; m = m.Add(1) {
		usd *= math.Exp(0.005 + 0.06*rng.NormFloat64())
		p, err := domain.NewPrice(usd)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.NewQuote(m.End(), p))
	}
	return out, nil
}

// clock is a time that a test can move.
type clock struct{ now time.Time }

func newClock() *clock { return &clock{time.Date(2026, time.June, 30, 20, 0, 0, 0, time.UTC)} }

func service(t *testing.T, db *store.Store, found evidence.Report, e exchange, c *clock) *app.Service {
	t.Helper()
	return app.NewService(db, registry{}, e, app.Worker{Calculator: worker(), Version: "1"}, nil, found, func() time.Time { return c.now })
}

func TestFollowChecksTheNumber(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, open(t), evidence.Report{}, exchange{}, newClock())
	if _, err := s.Follow(ctx, "OTHER", "42"); err == nil {
		t.Error("a ticker of another company was accepted")
	}
	if _, err := s.Follow(ctx, "EXM", ""); !errors.Is(err, sec.ErrNeedsContact) || !strings.Contains(err.Error(), "CIK") {
		t.Errorf("without a number or contact, got %v; want advice to give the CIK", err)
	}
	c, err := s.Follow(ctx, "exm", "42")
	if err != nil || c != (app.Company{Ticker: "EXM", Name: "Example Corp", CIK: "0000000042"}) {
		t.Errorf("got %v, %v", c, err)
	}
	if all, err := s.Companies(ctx); err != nil || len(all) != 1 || all[0] != c {
		t.Errorf("following %v, %v", all, err)
	}
}

func TestRefreshSurvivesAnExchangeThatIsDown(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), open(t)
	s := service(t, db, evidence.Report{}, exchange{down: true}, newClock())
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Refresh(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if text := fmt.Sprint(got); len(got) != 2 || got[0].Added == 0 || got[1].Error != "no answer; a price file can be imported instead" {
		t.Errorf("got %s; want accounts, and prices with an error", text)
	}
	if _, err := s.ImportPrices(ctx, "EMX", strings.NewReader("date,close\n2026-06-01,10\n")); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("prices of a company that is not followed: %v", err)
	}
	if n, err := s.ImportPrices(ctx, "EXM", strings.NewReader("date,close\n2026-06-01,10\n")); err != nil || n != 1 {
		t.Errorf("imported %d, %v", n, err)
	}
}

func TestUnfollowKeepsPastForecasts(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), ready(t, openWithResearch(t), evidence.Report{}, newClock())
	analyse(t, s)
	if err := s.Unfollow(ctx, "exm"); err != nil {
		t.Fatal(err)
	}
	if all, err := s.Companies(ctx); err != nil || len(all) != 0 {
		t.Errorf("still following %v, %v", all, err)
	}
	if r, err := s.Review(ctx); err != nil || r.Waiting != 2 {
		t.Errorf("%d forecasts are left, %v; want 2", r.Waiting, err)
	}
	if err := s.Unfollow(ctx, "EXM"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("removing it again gave %v", err)
	}
}

func TestRefreshingACompanyDownloadsResearchOnceADay(t *testing.T) {
	t.Parallel()
	ctx, c, downloads := context.Background(), newClock(), 0
	research := app.NewDataset("Research", func(context.Context) (map[timeline.Name][]timeline.Observation, error) {
		downloads++
		return nil, nil
	})
	s := app.NewService(open(t), registry{}, exchange{}, app.Worker{Calculator: worker(), Version: "1"}, []app.Dataset{research}, evidence.Report{}, func() time.Time { return c.now })
	if _, err := s.RefreshCompany(ctx, "EXM", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a company that is not followed gave %v", err)
	}
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	for i, want := range []struct{ sources, downloads int }{{3, 1}, {2, 1}, {3, 2}} {
		if i == 2 {
			c.now = c.now.AddDate(0, 0, 1)
		}
		got, err := s.RefreshCompany(ctx, "EXM", nil)
		if err != nil || len(got) != want.sources || downloads != want.downloads || got[len(got)-1].Ticker != "EXM" {
			t.Errorf("refresh %d: %+v, %v, %d downloads; want %+v", i, got, err, downloads, want)
		}
	}
}
