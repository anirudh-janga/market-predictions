package cboe_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/source/cboe"
)

func TestVIXKeepsTheLastCloseOfEachMonth(t *testing.T) {
	const header = "DATE,OPEN,HIGH,LOW,CLOSE\n"
	for name, c := range map[string]struct {
		file string
		want map[string]float64 // by month; nil for an error
	}{
		"months": {
			header + "01/30/1990,1,1,1,20\n01/31/1990,1,1,1,25\n02/27/1990,1,1,1,22\n03/01/1990,1,1,1,40\n",
			map[string]float64{"1990-01": 0.25, "1990-02": 0.22}, // March may not be over
		},
		"other columns": {"DATE,VIX\n01/30/1990,20\n", nil},
		"no days":       {header, nil},
		"not a number":  {header + "01/30/1990,1,1,1,n/a\n02/01/1990,1,1,1,20\n", nil},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(c.file))
		}))
		got, err := cboe.VIX(context.Background(), srv.Client(), srv.URL)
		srv.Close()
		if (err != nil) != (c.want == nil) || len(got) != len(c.want) {
			t.Errorf("%s: %v, %v", name, got, err)
			continue
		}
		for _, o := range got {
			if o.Value() != c.want[o.Month().String()] {
				t.Errorf("%s: %s is %v", name, o.Month(), o.Value())
			}
		}
	}
}
