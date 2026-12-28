package quotes_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/quotes"
)

func TestReadCSV(t *testing.T) {
	for name, file := range map[string]string{
		"plain":       "date,open,close\n2026-01-31,1,1234.5\n",
		"from Nasdaq": "\ufeff\"Date\",Close/Last,Volume\n01/31/2026,\"$1,234.50\",10\n",
	} {
		got, err := quotes.ReadCSV(strings.NewReader(file))
		if err != nil || len(got) != 1 {
			t.Errorf("%s: %v, %v", name, got, err)
			continue
		}
		if got[0].Day().String() != "2026-01-31" || got[0].Price().USD() != 1234.5 {
			t.Errorf("%s: got %v", name, got[0])
		}
	}
	for name, file := range map[string]string{
		"no header":       "2026-01-31,5\n",
		"empty":           "date,close\n",
		"not a number":    "date,close\n2026-01-31,N/A\n",
		"zero":            "date,close\n2026-01-31,0\n",
		"impossible date": "date,close\n2026-02-31,5\n",
	} {
		if _, err := quotes.ReadCSV(strings.NewReader(file)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// keeper keeps a token in memory.
type keeper struct{ token string }

func (k *keeper) Load() (string, error)   { return k.token, nil }
func (k *keeper) Save(token string) error { k.token = token; return nil }

// tiingo returns a client of a small copy of the service.
func tiingo(t *testing.T, k *keeper) *quotes.Tiingo {
	t.Helper()
	answers := map[string]string{
		"/tiingo/daily/AAPL": `{"ticker":"AAPL"}`,
		"/tiingo/daily/BRK-B/prices": `[
			{"date":"2020-08-28T00:00:00.000Z","close":400,"adjClose":90,"splitFactor":1.0},
			{"date":"2020-08-31T00:00:00.000Z","close":110,"adjClose":99,"splitFactor":4.0},
			{"date":"2020-09-01T00:00:00.000Z","close":60,"adjClose":54,"splitFactor":2.0}]`,
		"/tiingo/daily/NONE/prices":  `[]`,
		"/tiingo/daily/LIMIT/prices": `{"detail":"Too many requests."}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tiingo/daily/DROP/prices" {
			panic(http.ErrAbortHandler)
		}
		if r.Header.Get("Authorization") != "Token good" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"detail":"Invalid token."}`))
			return
		}
		if q := r.URL.Query(); strings.HasSuffix(r.URL.Path, "/prices") && (q.Get("startDate") != "2020-08-01" || q.Get("endDate") != "2020-09-30") {
			t.Errorf("query was %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(answers[r.URL.Path]))
	}))
	t.Cleanup(srv.Close)
	return quotes.NewTiingo(srv.Client(), srv.URL, k)
}

func fetch(t *testing.T, client *quotes.Tiingo, symbol string) ([]domain.Quote, error) {
	t.Helper()
	ticker, err := domain.NewTicker(symbol)
	if err != nil {
		t.Fatal(err)
	}
	first, err := domain.ParseDate("2020-08-01")
	if err != nil {
		t.Fatal(err)
	}
	return client.Fetch(context.Background(), ticker, first, first.AddDays(60))
}

func TestTiingoAdjustsForSplitsOnly(t *testing.T) {
	got, err := fetch(t, tiingo(t, &keeper{"good"}), "BRK-B")
	if err != nil || len(got) != 3 {
		t.Fatalf("got %v, %v", got, err)
	}
	for i, want := range []float64{50, 55, 60} {
		if got[i].Price().USD() != want {
			t.Errorf("%s: got %g, want %g", got[i].Day(), got[i].Price().USD(), want)
		}
	}
}

func TestTiingoSaysWhyThereAreNoPrices(t *testing.T) {
	for _, c := range []struct{ token, symbol, want string }{
		{"", "BRK-B", "no token yet"},
		{"bad", "BRK-B", "Invalid token."},
		{"good", "NONE", "no prices"},
		{"good", "LIMIT", "Too many requests."},
		{"good", "WRONG", "makes no sense"},
		{"good", "DROP", "no answer"},
	} {
		_, err := fetch(t, tiingo(t, &keeper{c.token}), c.symbol)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "http") {
			t.Errorf("%s with token %q: got %v; want %q, without the address", c.symbol, c.token, err, c.want)
		}
	}
}

func TestTiingoKeepsOnlyATokenThatWorks(t *testing.T) {
	k := &keeper{}
	client := tiingo(t, k)
	for _, token := range []string{" ", "bad"} {
		if err := client.Authorize(context.Background(), token); err == nil || k.token != "" || client.Needs() == "" {
			t.Errorf("token %q: %v, kept %q", token, err, k.token)
		}
	}
	if err := client.Authorize(context.Background(), " good\n"); err != nil || k.token != "good" || client.Needs() != "" {
		t.Errorf("a good token: %v, kept %q", err, k.token)
	}
}
