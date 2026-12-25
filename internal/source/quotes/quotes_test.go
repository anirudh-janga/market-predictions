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

func TestNasdaq(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/BRK.B/historical", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fromdate") != "2026-01-01" {
			t.Errorf("query was %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"data":{"tradesTable":{"rows":[{"date":"01/30/2026","close":"$480.10"}]}}}`))
	})
	mux.HandleFunc("/NONE/historical", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":null,"status":{"rCode":400}}`))
	})
	mux.HandleFunc("/DROP/historical", func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler) // what Nasdaq did to the machines used for development
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	client := quotes.NewNasdaq(srv.Client(), srv.URL)
	first, err := domain.ParseDate("2026-01-01")
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(symbol string) ([]domain.Quote, error) {
		ticker, err := domain.NewTicker(symbol)
		if err != nil {
			t.Fatal(err)
		}
		return client.Fetch(context.Background(), ticker, first, first.AddDays(30))
	}
	got, err := fetch("BRK-B")
	if err != nil || len(got) != 1 || got[0].Price().USD() != 480.10 {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := fetch("NONE"); err == nil {
		t.Error("an unknown symbol gave no error")
	}
	if _, err := fetch("DROP"); err == nil || !strings.Contains(err.Error(), "no answer") || strings.Contains(err.Error(), srv.URL) {
		t.Errorf("a dropped connection gave %v; want a short reason without the address", err)
	}
}
