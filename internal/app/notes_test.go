package app_test

import (
	"context"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
)

func TestNotes(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, open(t), evidence.Report{}, exchange{}, newClock())
	if _, err := s.Follow(ctx, "EXM", "42"); err != nil {
		t.Fatal(err)
	}
	const page = "https://example.com/report"
	for i, want := range []bool{true, false} {
		if added, err := s.AddNote(ctx, "exm", " Sales grew.\r\nCosts too. ", page); err != nil || added != want {
			t.Errorf("time %d: added = %v, %v", i+1, added, err)
		}
	}
	if added, err := s.AddNote(ctx, app.USMarket, "Rates rose.", page); err != nil || !added {
		t.Errorf("a note on the market: %v, %v", added, err)
	}
	want := app.Note{Subject: "EXM", Made: "2026-06-30", Source: page, Text: "Sales grew.\nCosts too."}
	if got, err := s.Notes(ctx, "EXM"); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
	for name, bad := range map[string][3]string{
		"not followed":      {"OTHER", "x", page},
		"no source":         {"EXM", "x", ""},
		"not a web address": {"EXM", "x", "file:///etc/passwd"},
		"empty":             {"EXM", " \n", page},
		"too long":          {"EXM", strings.Repeat("x", 2001), page},
	} {
		if _, err := s.AddNote(ctx, bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%s: the note was kept", name)
		}
	}
	if _, err := s.Notes(ctx, "EXMM"); err == nil {
		t.Error("a ticker that is not followed has notes")
	}
}

func TestNotesCannotTakeOverTheTerminal(t *testing.T) {
	t.Parallel()
	ctx, s := context.Background(), service(t, open(t), evidence.Report{}, exchange{}, newClock())
	if _, err := s.AddNote(ctx, app.USMarket, "Revenue\t$5bn\x1b[2J \u202eup so\u00adft", "https://example.com/\u202ea"); err != nil {
		t.Fatal(err)
	}
	want := app.Note{Subject: app.USMarket, Made: "2026-06-30", Source: "https://example.com/%E2%80%AEa", Text: "Revenue $5bn [2J up so\u00adft"}
	if got, err := s.Notes(ctx, app.USMarket); err != nil || len(got) != 1 || got[0] != want {
		t.Errorf("got %+q, %v; want %+q", got, err, want)
	}
}
