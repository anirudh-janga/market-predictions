package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/cli"
)

// service answers with fixed results.
type service struct{ down bool }

func (service) Follow(_ context.Context, ticker, cik string) (app.Company, error) {
	return app.Company{Ticker: ticker, Name: "Example Corp", CIK: cik}, nil
}
func (service) Companies(context.Context) ([]app.Company, error) {
	return []app.Company{{Ticker: "EXM", Name: "Example Corp", CIK: "42"}}, nil
}
func (s service) Refresh(context.Context) ([]app.Refreshed, error) {
	if s.down {
		return []app.Refreshed{{Dataset: "EXM prices", Error: "no answer"}}, errors.New("nothing could be refreshed")
	}
	return []app.Refreshed{{Dataset: "EXM prices", Added: 3}}, nil
}
func (service) ImportPrices(_ context.Context, _ string, csv io.Reader) (int, error) {
	text, err := io.ReadAll(csv)
	return strings.Count(string(text), "\n"), err
}
func (service) Analyse(_ context.Context, ticker string) (app.Analysis, error) {
	return app.Analysis{
		Notice: app.Notice, Company: app.Company{Ticker: ticker, Name: "Example Corp"}, Price: 12.5, MarketValue: 2.5e9,
		Lean:     app.Lean{Summary: "neutral: no model here has shown that it can tell"},
		Outlooks: []app.Outlook{{Years: 5, Return: 0.05, Low: -0.1, High: 0.2, Level: 0.8, Gains: 0.7, BeatsMarket: 0.45}},
		Reasons:  []app.Reason{{Model: "value", Side: "for", Finding: "cheap", Grades: []app.Grade{{Years: 1, Grade: "D"}, {Years: 3, Grade: "D"}, {Years: 5, Grade: "C"}}}},
		Caveats:  []string{"mind this"},
	}, nil
}
func (s service) Compare(ctx context.Context, tickers ...string) (app.Comparison, error) {
	if len(tickers) == 1 && tickers[0] == "NONE" {
		return app.Comparison{Failed: failures(tickers)}, nil
	}
	a, err := s.Analyse(ctx, "EXM")
	return app.Comparison{Notice: app.Notice, Basis: "chance", Companies: []app.Analysis{a}, Failed: failures(tickers)}, err
}
func failures(tickers []string) []app.Failure {
	var out []app.Failure
	for _, t := range tickers {
		out = append(out, app.Failure{Ticker: t, Reason: "no prices"})
	}
	return out
}

func (service) Evidence() app.Evidence {
	return app.Evidence{Notice: app.Notice, Summary: "0 of 45 tests support a model."}
}
func (service) Review(context.Context) (app.Review, error) {
	return app.Review{Notice: app.Notice, Judged: 2, Inside: 1, NoPrice: 1}, nil
}

func (service) Kinds() []app.Kind { return []app.Kind{{Name: "returns", Title: "Average return"}} }
func (service) CalculateAll(_ context.Context, subject string, _ ...string) (done []app.Calculation, failed []string) {
	if subject == "NONE" {
		return nil, []string{"follow it first"}
	}
	return []app.Calculation{{
		Notice: app.Notice, Title: "Average return", Subject: subject, Evidence: "describes the past",
		Lines: []app.Line{{Label: "Average", Text: "7.5% a year"}}, Figures: map[string]any{"mean": 0.006},
	}}, []string{"chaos: too few months"}
}
func (s service) Calculations(ctx context.Context, subject string) ([]app.Calculation, error) {
	done, _ := s.CalculateAll(ctx, subject)
	return done, nil
}
func (service) AddNote(_ context.Context, _, _, source string) (bool, error) {
	return source != "", nil
}
func (service) Notes(_ context.Context, subject string) ([]app.Note, error) {
	return []app.Note{{Subject: subject, Made: "2026-06-30", Source: "https://example.com", Text: "Sales grew.\nCosts too."}}, nil
}

func (service) Opinions(_ context.Context, ticker string) ([]app.Opinion, error) {
	return []app.Opinion{{Ticker: ticker, Made: "2026-06-30", Author: "claude-code", Lean: "neutral", Text: "Nothing stands out."}}, nil
}

func run(t *testing.T, s service, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	root := cli.New(func(context.Context) (cli.Service, error) { return s, nil })
	root.SetOut(&out)
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	return out.String(), err
}

func TestResultsBeginWithTheNotice(t *testing.T) {
	for _, args := range [][]string{{"analyse", "EXM"}, {"compare"}, {"evidence"}, {"review"}, {"calculate", "EXM"}, {"notes", "EXM"}, {"opinions", "EXM"}, {"help"}} {
		out, err := run(t, service{}, args...)
		if err != nil || !strings.HasPrefix(out, app.Notice) {
			t.Errorf("%v: %v, output begins %.80q", args, err, out)
		}
	}
}

func TestAnalysisText(t *testing.T) {
	out, err := run(t, service{}, "analyze", "EXM")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"$2.5 billion", "──●──", "-10.0% to +20.0%", "45%", "D/D/C", "mind this", "no model here"} {
		if !strings.Contains(out, want) {
			t.Errorf("the text lacks %q:\n%s", want, out)
		}
	}
}

func TestCalculationText(t *testing.T) {
	out, err := run(t, service{}, "calculate", "EXM")
	if err != nil || !strings.Contains(out, "7.5% a year") || !strings.Contains(out, "describes the past") || !strings.Contains(out, "too few months") {
		t.Errorf("%v, output:\n%s", err, out)
	}
	if _, err := run(t, service{}, "calculate", "NONE"); err == nil {
		t.Error("nothing could be calculated, but the command succeeded")
	}
}

func TestJSON(t *testing.T) {
	for _, args := range [][]string{
		{"follow", "EXM", "--cik", "42"}, {"companies"}, {"refresh"}, {"analyse", "EXM"},
		{"compare", "EXM"}, {"evidence"}, {"review"}, {"calculate", "EXM"}, {"notes", "EXM"}, {"opinions", "EXM"},
	} {
		out, err := run(t, service{}, append(args, "--json")...)
		if err != nil || !json.Valid([]byte(out)) {
			t.Errorf("%v: %v, output %.80q", args, err, out)
		}
	}
}

func TestFailedRefreshShowsWhyAndFails(t *testing.T) {
	out, err := run(t, service{down: true}, "refresh")
	if err == nil || !strings.Contains(out, "no answer") {
		t.Errorf("error %v, output %q", err, out)
	}
}

func TestImportPrices(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prices.csv")
	if err := os.WriteFile(file, []byte("date,close\n2026-01-02,5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, service{}, "import-prices", "EXM", file); err != nil || !strings.Contains(out, "2 prices") {
		t.Errorf("%v, %q", err, out)
	}
	if _, err := run(t, service{}, "import-prices", "EXM", file+".missing"); err == nil {
		t.Error("a missing file was accepted")
	}
}

func TestHelpNeedsNoDatabase(t *testing.T) {
	root := cli.New(func(context.Context) (cli.Service, error) { return nil, errors.New("no database") })
	var out strings.Builder
	root.SetOut(&out)
	root.SetArgs([]string{"--help"})
	if err := root.Execute(); err != nil || !strings.HasPrefix(out.String(), app.Notice) {
		t.Errorf("%v, %.80q", err, out.String())
	}
	root.SetArgs([]string{"companies"})
	if err := root.Execute(); err == nil {
		t.Error("a command ran without its database")
	}
}

func TestTotalFailureIsAnError(t *testing.T) {
	if out, err := run(t, service{}, "compare", "NONE"); err == nil || !strings.Contains(out, "NONE") {
		t.Errorf("comparing nothing: %v, %q", err, out)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	root := cli.New(func(context.Context) (cli.Service, error) { return service{}, nil })
	root.SetOut(io.Discard)
	root.SetArgs([]string{"refresh"})
	if err := root.ExecuteContext(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("an interrupted refresh returned %v", err)
	}
}
