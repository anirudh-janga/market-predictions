package evidence_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/domain"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

// strong returns a finding that meets every registered rule.
func strong() evidence.Finding {
	return evidence.Finding{
		Model: "value", Years: 1,
		Development: evidence.Development{RSquared: 0.02, HolmPValue: 0.01},
		Holdout:     &evidence.Holdout{Blocks: 18, RSquared: 0.01, PValue: 0.05, Coverage: 0.8},
		Replication: &evidence.Replication{PValue: 0.01},
		Economics:   &evidence.Economics{DeflatedSharpe: 0.95},
	}
}

func TestGradesFollowTheRegisteredRules(t *testing.T) {
	for _, c := range []struct {
		name  string
		spoil func(*evidence.Finding)
		want  evidence.Grade
	}{
		{"everything met", func(*evidence.Finding) {}, evidence.Strong},
		{"no replication abroad", func(f *evidence.Finding) { f.Replication.PValue = 0.05 }, evidence.Moderate},
		{"replication impossible", func(f *evidence.Finding) { f.Replication = nil }, evidence.Moderate},
		{"costs eat the return", func(f *evidence.Finding) { f.Economics.DeflatedSharpe = 0.89 }, evidence.Moderate},
		{"holdout not significant", func(f *evidence.Finding) { f.Holdout.PValue = 0.10 }, evidence.Weak},
		{"intervals too narrow", func(f *evidence.Finding) { f.Holdout.Coverage = 0.64 }, evidence.Weak},
		{"intervals too wide", func(f *evidence.Finding) { f.Holdout.Coverage = 0.96 }, evidence.Weak},
		{"too few separate outcomes", func(f *evidence.Finding) { f.Holdout.Blocks = 4 }, evidence.Weak},
		{"holdout worse than baseline", func(f *evidence.Finding) { f.Holdout.RSquared = 0 }, evidence.NotSupported},
		{"development not significant", func(f *evidence.Finding) { f.Development.HolmPValue = 0.05 }, evidence.NotSupported},
		{"development worse than baseline", func(f *evidence.Finding) { f.Development.RSquared = -0.1 }, evidence.NotSupported},
		{"holdout not run", func(f *evidence.Finding) { f.Holdout = nil }, evidence.Untested},
	} {
		f := strong()
		c.spoil(&f)
		if got := f.Grade(); got != c.want {
			t.Errorf("%s: graded %s, want %s", c.name, got, c.want)
		}
	}
}

func TestWeightsAndLetters(t *testing.T) {
	want := map[evidence.Grade]struct {
		letter string
		weight float64
	}{
		evidence.Strong: {"A", 1}, evidence.Moderate: {"B", 0.75}, evidence.Weak: {"C", 0.25},
		evidence.NotSupported: {"D", 0}, evidence.Untested: {"-", 0},
	}
	for g, w := range want {
		if g.Letter() != w.letter || g.Weight() != w.weight {
			t.Errorf("%s: %s with weight %v, want %s with %v", g, g.Letter(), g.Weight(), w.letter, w.weight)
		}
	}
}

func TestReportSurvivesSaving(t *testing.T) {
	r := evidence.Report{DataThrough: "2026-10", Findings: []evidence.Finding{strong()}}
	var b bytes.Buffer
	if err := r.Write(&b); err != nil {
		t.Fatal(err)
	}
	got, err := evidence.Read(&b)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, r) {
		t.Errorf("read back %+v, want %+v", got, r)
	}
	if _, ok := got.Find("value", domain.OneYear); !ok {
		t.Error("the finding was not found")
	}
	if _, ok := got.Find("value", domain.FiveYears); ok {
		t.Error("a finding was invented for an untested horizon")
	}
	if _, err := evidence.Read(bytes.NewBufferString(`{"grade": "A"}`)); err == nil {
		t.Error("a report with a grade written into it was accepted")
	}
}
