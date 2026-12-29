package evidence_test

import (
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// The documentation says that no model is supported. If a later study changes that, the
// documents must change with it.
func TestPublishedResultsMatchTheDocumentation(t *testing.T) {
	r, err := evidence.Published()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 26 {
		t.Errorf("%d findings, want 26", len(r.Findings))
	}
	for _, f := range r.Findings {
		if f.Grade() != evidence.NotSupported {
			t.Errorf("%s at %d months is graded %s; docs/EVIDENCE.md says none is supported", f.Model, f.Months, f.Grade())
		}
	}
}
