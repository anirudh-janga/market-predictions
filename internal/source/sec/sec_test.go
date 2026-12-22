package sec_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/source/sec"
)

// The figures are invented; the layout is the SEC's.
const facts = `{"facts": {
 "dei": {"EntityCommonStockSharesOutstanding": {"units": {"shares": [
  {"end": "2024-10-18", "val": 1000, "form": "10-K", "filed": "2024-11-01"}]}}},
 "us-gaap": {
  "StockholdersEquity": {"units": {"USD": [
   {"end": "2023-09-30", "val": 50, "form": "10-K", "filed": "2023-11-03"},
   {"end": "2023-09-30", "val": 55, "form": "10-K", "filed": "2024-11-01"},
   {"end": "2024-06-30", "val": 99, "form": "10-Q", "filed": "2024-08-01"},
   {"end": "2024-09-28", "val": 60, "form": "10-K", "filed": "2024-11-01"}]}},
  "NetIncomeLoss": {"units": {"USD": [
   {"start": "2024-07-01", "end": "2024-09-28", "val": 3, "form": "10-K", "filed": "2024-11-01"},
   {"start": "2023-10-01", "end": "2024-09-28", "val": 12, "form": "10-K", "filed": "2024-11-01"}]}},
  "SalesRevenueNet": {"units": {"USD": [
   {"start": "2016-10-01", "end": "2017-09-30", "val": 70, "form": "10-K", "filed": "2017-11-03"}]}},
  "RevenueFromContractWithCustomerExcludingAssessedTax": {"units": {"USD": [
   {"start": "2023-10-01", "end": "2024-09-28", "val": 90, "form": "10-K", "filed": "2024-11-01"}]}}
 }}}`

func number(t *testing.T) domain.CIK {
	t.Helper()
	c, err := domain.ParseCIK("42")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// publisher serves the SEC's pages and records the last User-Agent.
func publisher(t *testing.T, contact string) (client *sec.Client, agent *string) {
	t.Helper()
	agent = new(string)
	serve := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			*agent = r.UserAgent()
			_, _ = w.Write([]byte(body))
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/xbrl/companyfacts/CIK0000000042.json", serve(facts))
	mux.HandleFunc("/submissions/CIK0000000042.json", serve(`{"name": "Example Corp", "tickers": ["EXM", "EXM-PA?"]}`))
	mux.HandleFunc("/list", serve(`{"0": {"cik_str": 42, "ticker": "EXM", "title": "Example Corp"}}`))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return sec.NewClient(srv.Client(), srv.URL, srv.URL+"/list", contact), agent
}

func TestAccountsAreAsFirstFiled(t *testing.T) {
	client, _ := publisher(t, "")
	accounts, err := client.Accounts(context.Background(), number(t))
	if err != nil {
		t.Fatal(err)
	}
	type figure struct {
		month, public string
		value         float64
	}
	for item, want := range map[sec.Item][]figure{
		sec.Equity:    {{"2023-09", "2023-11-03", 50}, {"2024-09", "2024-11-01", 60}}, // not the restated 55, nor a quarter
		sec.NetIncome: {{"2024-09", "2024-11-01", 12}},                                // not the last quarter
		sec.Revenue:   {{"2017-09", "2017-11-03", 70}, {"2024-09", "2024-11-01", 90}}, // across a change of tag
		sec.Shares:    {{"2024-10", "2024-11-01", 1000}},
		sec.Assets:    nil,
	} {
		var got []figure
		for _, o := range accounts[item] {
			got = append(got, figure{o.Month().String(), o.Public().String(), o.Value()})
		}
		if len(got) != len(want) {
			t.Errorf("%s: got %v, want %v", item, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: got %v, want %v", item, got[i], want[i])
			}
		}
	}
}

func TestCompany(t *testing.T) {
	client, _ := publisher(t, "")
	c, err := client.Company(context.Background(), number(t))
	if err != nil {
		t.Fatal(err)
	}
	if c.Name() != "Example Corp" || len(c.Tickers()) != 1 || c.Tickers()[0].String() != "EXM" {
		t.Errorf("got %q with tickers %v", c.Name(), c.Tickers())
	}
	other, err := domain.ParseCIK("7")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Company(context.Background(), other); !errors.Is(err, sec.ErrUnknownCompany) {
		t.Errorf("an unknown company gave %v", err)
	}
}

func TestContactIsOnlySentWhenGiven(t *testing.T) {
	ticker, err := domain.NewTicker("exm")
	if err != nil {
		t.Fatal(err)
	}
	anonymous, _ := publisher(t, "")
	if _, err := anonymous.Find(context.Background(), ticker); !errors.Is(err, sec.ErrNeedsContact) {
		t.Errorf("without a contact, got %v", err)
	}
	named, agent := publisher(t, "someone@example.com")
	found, err := named.Find(context.Background(), ticker)
	if err != nil || found != number(t) {
		t.Errorf("found %v, %v", found, err)
	}
	if *agent != "marketpred/1.0 someone@example.com" {
		t.Errorf("User-Agent was %q", *agent)
	}
}
