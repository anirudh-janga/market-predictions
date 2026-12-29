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

	"github.com/anirudh-janga/market-predictions/internal/premium"
	"github.com/anirudh-janga/market-predictions/internal/series"
	"github.com/anirudh-janga/market-predictions/internal/source/french"
	"github.com/anirudh-janga/market-predictions/internal/timeline"
)

// The figures below are invented; only the layout follows the library.
const decileFile = `Notes about the file.
Missing data are indicated by -99.99 or -999.

  Value Weight Returns -- Monthly
,Lo 30,Lo 10,2-Dec,3-Dec,4-Dec,5-Dec,6-Dec,7-Dec,8-Dec,9-Dec,Hi 10
192607,   50.00,    1.00,    2.00,    3.00,    4.00,    5.00,    6.00,    7.00,    8.00,    9.00,   10.00
192608,   50.00,  -99.99,    2.50,    3.00,    4.00,    5.00,    6.00,    7.00,    8.00,    9.00, -999

  Equal Weight Returns -- Monthly
,Lo 30,Lo 10,2-Dec,3-Dec,4-Dec,5-Dec,6-Dec,7-Dec,8-Dec,9-Dec,Hi 10
192607,   70.00,   70.00,   70.00,   70.00,   70.00,   70.00,   70.00,   70.00,   70.00,   70.00,   70.00
`

const factorFile = "Notes.\r\n\r\n,Mkt-RF,SMB,HML,RMW,CMA,RF\r\n199007    ,0.77    ,0.60   ,-0.36    ,0.21    ,1.35    ,0.68\r\n" +
	"\r\n Annual Factors: January-December\r\n,Mkt-RF,SMB,HML,RMW,CMA,RF\r\n  1991,  29.44,  -3.05,  -3.36,   3.12, 1, 2\r\n"

// Rows end with the 100th percentile, a trailing comma and a carriage return.
const breakpointFile = "Notes about 1 file.\r\n\r\n  ,<= 0,>0\r\n" +
	"1926,     3,   428, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 999,\r\n" +
	"\r\nCopyright 2026"

func dataset(t *testing.T, name string) french.Dataset {
	t.Helper()
	for _, d := range french.Datasets() {
		if d.Name() == name {
			return d
		}
	}
	t.Fatalf("no dataset %s", name)
	return french.Dataset{}
}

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

// fetch reads text as the named file through the client.
func fetch(t *testing.T, name, text string) (french.Observations, error) {
	t.Helper()
	return french.NewClient(serve(t, name, text)).Fetch(context.Background(), dataset(t, name))
}

func only(t *testing.T, obs []timeline.Observation, month string, want float64) {
	t.Helper()
	if len(obs) != 1 || obs[0].Month().String() != month || math.Abs(obs[0].Value()-want) > 1e-12 {
		t.Errorf("got %+v, want only %v in %s", obs, want, month)
	}
}

func TestDeciles(t *testing.T) {
	got, err := fetch(t, "Portfolios_Formed_on_BE-ME", decileFile)
	if err != nil {
		t.Fatal(err)
	}
	// August is missing for the outer deciles, and must not become a -99.99% return.
	only(t, got[series.Decile(premium.Value, 1)], "1926-07", 0.01)
	only(t, got[series.Decile(premium.Value, 10)], "1926-07", 0.10)
	if n := len(got[series.Decile(premium.Value, 2)]); n != 2 {
		t.Errorf("decile 2 has %d months; the equal-weighted table may have been read", n)
	}
	if len(got) != 10 {
		t.Errorf("got %d series, want ten deciles", len(got))
	}
}

func TestFactors(t *testing.T) {
	got, err := fetch(t, "F-F_Research_Data_Factors", factorFile)
	if err != nil {
		t.Fatal(err)
	}
	only(t, got[series.MarketExcess], "1990-07", 0.0077)
	only(t, got[series.Bills], "1990-07", 0.0068)

	if _, err := fetch(t, "F-F_Research_Data_Factors", strings.ReplaceAll(factorFile, "Mkt-RF", "Market")); err == nil {
		t.Error("a file without the market was accepted")
	}
}

func TestBreakpointsDescribeJune(t *testing.T) {
	got, err := fetch(t, "BE-ME_Breakpoints", breakpointFile)
	if err != nil {
		t.Fatal(err)
	}
	only(t, got[series.Breakpoint(premium.Value, 5)], "1926-06", 1)
	only(t, got[series.Breakpoint(premium.Value, 95)], "1926-06", 19)

	if _, err := fetch(t, "OP_Breakpoints", breakpointFile); err == nil {
		t.Error("a file with an unexpected extra column was accepted")
	}
}

func TestUnexpectedFilesAreRejected(t *testing.T) {
	tests := map[string]string{
		"wrong weighting":   strings.Replace(decileFile, "Value Weight", "Equal Weight", 1),
		"no table":          "Nothing here.",
		"short row":         strings.Replace(decileFile, "192607,   50.00,", "192607,", 1),
		"impossible return": strings.Replace(decileFile, " 1.00,", " -150,", 1),
		"not a number":      strings.Replace(decileFile, " 1.00,", " n/a,", 1),
	}
	for name, text := range tests {
		if _, err := fetch(t, "Portfolios_Formed_on_BE-ME", text); err == nil {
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
