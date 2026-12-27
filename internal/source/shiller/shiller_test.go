package shiller_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/shiller"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// The figures are invented; only the layout follows the workbook.
func rows() [][]string {
	return [][]string{
		{"", "S&P", "", "", ""},
		{"Date", "P", "D", "E", "CPI"},
		{"2023.09", "4,100.50", "68.5", "179", "304.1"},
		{"2023.1", "4200", "", "", "305"},
		{"2023.11", "4300", "", "", "305.5"},
		{"", "Note about the last row", "", "", ""},
	}
}

func TestPublicationLags(t *testing.T) {
	got, err := shiller.Parse(rows())
	if err != nil {
		t.Fatal(err)
	}
	for name, public := range map[timeline.Name]string{
		series.StockPrice: "2023-09-30", series.CPI: "2023-10-31",
		series.Earnings: "2024-03-31", series.Dividend: "2024-03-31",
	} {
		if first := got[name][0]; first.Public().String() != public {
			t.Errorf("%s for September became public on %s, want %s", name, first.Public(), public)
		}
	}
}

func TestParseReadsFormattedAndBlankCells(t *testing.T) {
	got, err := shiller.Parse(rows())
	if err != nil {
		t.Fatal(err)
	}
	prices, err := timeline.NewSeries(series.StockPrice, got[series.StockPrice])
	if err != nil {
		t.Fatal(err)
	}
	first, last := prices.Span()
	if first.String() != "2023-09" || last.String() != "2023-11" {
		t.Errorf("prices run from %s to %s", first, last)
	}
	if x := got[series.StockPrice][0].Value(); x != 4100.5 {
		t.Errorf("first price = %v", x)
	}
	if n := len(got[series.Earnings]); n != 1 {
		t.Errorf("%d earnings figures, want 1: blanks are not zeros", n)
	}
}

func TestParseRejectsDamagedData(t *testing.T) {
	gap := rows()
	gap[3][0] = "2023.12"
	negative := rows()
	negative[2][1] = "-5"
	for name, r := range map[string][][]string{"gap": gap, "negative price": negative, "no data": rows()[:2]} {
		if _, err := shiller.Parse(r); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFetchReportsAFileThatIsNotAWorkbook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>moved</html>"))
	}))
	defer srv.Close()
	if _, err := shiller.Fetch(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Error("a web page was read as a workbook")
	}
}
