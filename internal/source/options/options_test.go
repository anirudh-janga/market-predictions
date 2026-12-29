package options_test

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/options"
)

// service answers like Market Data. Apple's price rises and falls by 1% in turn from June to
// 8 November 2010, so each day has the same squared return. Options are quoted on the 29th of
// a month alone, from September with volatilities.
func service(t *testing.T, chain string) *options.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		date := r.URL.Query().Get("date")
		switch {
		case r.URL.Path == "/stocks/candles/D/AAPL/":
			var days, closes []string
			for d := time.Date(2010, time.June, 30, 4, 0, 0, 0, time.UTC); d.Month() < time.November || d.Day() < 9; d = d.AddDate(0, 0, 1) {
				days, closes = append(days, fmt.Sprint(d.Unix())), append(closes, fmt.Sprint(100+len(closes)%2))
			}
			_, _ = fmt.Fprintf(w, `{"s":"ok","t":[%s],"c":[%s]}`, strings.Join(days, ","), strings.Join(closes, ","))
		case r.URL.Path != "/options/chain/AAPL/" || r.URL.Query().Get("dte") != "45-150" || r.URL.Query().Get("strikeLimit") != "2":
			t.Errorf("asked for %s", r.URL)
		case !strings.HasSuffix(date, "-29"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"s":"no_data","errmsg":"Market closed on this date."}`))
		case date < "2010-09":
			_, _ = w.Write([]byte(`{"s":"ok","dte":[91],"iv":[null]}`))
		default:
			w.WriteHeader(http.StatusNonAuthoritativeInfo) // as the service does for good answers
			_, _ = w.Write([]byte(chain))
		}
	}))
	t.Cleanup(srv.Close)
	return options.NewClient(srv.Client(), srv.URL)
}

func TestAppleByMonth(t *testing.T) {
	c := service(t, `{"s":"ok","dte":[91,91,91,91,120],"iv":[0.2,0.3,null,0.4,0.9]}`)
	got, err := c.Apple(context.Background(), domain.MonthOf(2010, time.November))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(got.Variance); n != 4 || got.Variance[0].Month() != domain.MonthOf(2010, time.July) { // November has 8 days
		t.Fatalf("%d months of variance: %v", n, got.Variance)
	}
	if want := math.Pow(math.Log(1.01), 2); math.Abs(got.Variance[0].Value()-want) > 1e-12 {
		t.Errorf("variance %v, want %v", got.Variance[0].Value(), want)
	}
	if n := len(got.Implied); n != 3 || math.Abs(got.Implied[0].Value()-0.3) > 1e-12 { // the mean of one expiry
		t.Errorf("%d months of implied volatility: %v", n, got.Implied)
	}
}

func TestAppleSaysWhatWentWrong(t *testing.T) {
	for chain, want := range map[string]string{
		`{"s":"ok","dte":[91,91],"iv":[0.2]}`: "differ in length",
		`<html>`:                              "makes no sense",
		`{"s":"error","errmsg":"Request limit reached."}`: "Request limit reached",
	} {
		_, err := service(t, chain).Apple(context.Background(), domain.MonthOf(2010, time.November))
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "2010-09") {
			t.Errorf("%s: %v", chain, err)
		}
	}
}
