package evidence_test

import (
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// The documentation says that only the volatility models are supported. If a later study
// changes that, the documents must change with it.
func TestPublishedResultsMatchTheDocumentation(t *testing.T) {
	r, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 30 {
		t.Errorf("%d findings, want 30", len(r.Findings))
	}
	for _, f := range r.Findings {
		want := evidence.NotSupported
		if f.Study == evidence.StudyVolatility {
			want = evidence.Weak
		}
		if f.Grade() != want {
			t.Errorf("%s at %d months is graded %s; docs/EVIDENCE.md says %s", f.Model, f.Months, f.Grade(), want)
		}
	}
}

func TestThePublishedBlendIsUsed(t *testing.T) {
	found, err := evidence.PublishedBlend()
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("%d horizons, want 2", len(found))
	}
	for _, b := range found {
		if !b.Used() || b.Grade() != evidence.Weak || b.Share != 0.4 {
			t.Errorf("%d months: used %v, grade %s, share %v; docs/EVIDENCE.md says yes, weak and 40%%", b.Months, b.Used(), b.Grade(), b.Share)
		}
	}
}
