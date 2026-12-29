package french_test

import (
	"archive/zip"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// The figures below are invented; only the layout follows the library.
const factorFile = "Notes.\r\n\r\n,Mkt-RF,SMB,HML,RMW,CMA,RF\r\n199007    ,0.77    ,0.60   ,-0.36    ,0.21    ,1.35    ,0.68\r\n" +
	"\r\n Annual Factors: January-December\r\n,Mkt-RF,SMB,HML,RMW,CMA,RF\r\n  1991,  29.44,  -3.05,  -3.36,   3.12, 1, 2\r\n"

// serve offers text as the named file, and returns a client and address to get it.
func serve(t *testing.T, name, text string) (*http.Client, string) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/"+name+"_CSV.zip", func(w http.ResponseWriter, _ *http.Request) {
		z := zip.NewWriter(w)
		f, err := z.Create(name + ".csv")
		if err == nil {
			_, err = f.Write([]byte(text))
		}
		if err == nil {
			err = z.Close()
		}
		if err != nil {
			t.Error(err)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.Client(), srv.URL
}

// fetch reads text as the file of monthly factors through the client.
func fetch(t *testing.T, text string) (french.Observations, error) {
	t.Helper()
	return french.NewClient(serve(t, "F-F_Research_Data_Factors", text)).Fetch(context.Background(), french.Datasets()[0])
}

func only(t *testing.T, obs []timeline.Observation, month string, want float64) {
	t.Helper()
	if len(obs) != 1 || obs[0].Month().String() != month || math.Abs(obs[0].Value()-want) > 1e-12 {
		t.Errorf("got %+v, want only %v in %s", obs, want, month)
	}
}

func TestFactors(t *testing.T) {
	got, err := fetch(t, factorFile)
	if err != nil {
		t.Fatal(err)
	}
	only(t, got[series.MarketExcess], "1990-07", 0.0077)
	only(t, got[series.Bills], "1990-07", 0.0068)

	if _, err := fetch(t, strings.ReplaceAll(factorFile, "Mkt-RF", "Market")); err == nil {
		t.Error("a file without the market was accepted")
	}
}

// The library marks a missing figure with a code that must not become a return.
func TestMissingFiguresAreLeftOut(t *testing.T) {
	missing := "199006, -99.99, 1, 1, 1, 1, 0.5\r\n199007    ,0.77"
	got, err := fetch(t, strings.Replace(factorFile, "199007    ,0.77", missing, 1))
	if err != nil {
		t.Fatal(err)
	}
	only(t, got[series.MarketExcess], "1990-07", 0.0077)
	if n := len(got[series.Bills]); n != 2 {
		t.Errorf("bills have %d months, want 2", n)
	}
}

func TestUnexpectedFilesAreRejected(t *testing.T) {
	tests := map[string]string{
		"no table":          "Nothing here.",
		"short row":         strings.Replace(factorFile, ",0.77", "", 1),
		"impossible return": strings.Replace(factorFile, "0.77", "-150", 1),
		"not a number":      strings.Replace(factorFile, "0.77", "n/a", 1),
	}
	for name, text := range tests {
		if _, err := fetch(t, text); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestDailyReturnsAreSummedUpByMonth(t *testing.T) {
	var file strings.Builder
	file.WriteString("Notes.\n\n,Mkt-RF,SMB,HML,RF\n")
	for day := 1; day <= 31; day++ {
		fmt.Fprintf(&file, "202001%02d, 0.99, 0, 0, 0.01\n", day)
	}
	for day := 1; day <= 20; day++ { // the month is not over
		fmt.Fprintf(&file, "202002%02d, 0.99, 0, 0, 0.01\n", day)
	}
	got, err := french.NewClient(serve(t, "F-F_Research_Data_Factors_daily", file.String())).Fetch(context.Background(), french.DailyDatasets()[0])
	if err != nil {
		t.Fatal(err)
	}
	only(t, got[series.DailyGrowth(series.DailyMarket)], "2020-01", 31*math.Log(1.01))
	only(t, got[series.DailyVariance(series.DailyMarket)], "2020-01", math.Log(1.01)*math.Log(1.01))
}
