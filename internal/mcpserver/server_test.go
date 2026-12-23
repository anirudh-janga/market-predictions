package mcpserver_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/evidence"
	"github.com/anirudh-janga/market-predictions/internal/mcpserver"
)

// service knows one company, EXM. Results that it leaves empty have null lists.
type service struct{}

func (service) Follow(_ context.Context, ticker, cik string) (app.Company, error) {
	return app.Company{Ticker: ticker, CIK: cik}, nil
}
func (service) Refresh(context.Context) ([]app.Refreshed, error) {
	return []app.Refreshed{{Dataset: "EXM prices", Error: "no answer"}}, nil
}
func (service) ImportPrices(_ context.Context, _ string, csv io.Reader) (int, error) {
	text, err := io.ReadAll(csv)
	return strings.Count(string(text), "\n"), err
}
func (service) Analyse(_ context.Context, ticker string) (app.Analysis, error) {
	if ticker != "EXM" {
		return app.Analysis{}, errors.New("company not found; follow it first")
	}
	return app.Analysis{Notice: app.Notice, Price: 5}, nil
}
func (service) Compare(_ context.Context, tickers ...string) (app.Comparison, error) {
	return app.Comparison{Notice: app.Notice, Failed: tickers}, nil
}
func (service) Evidence() app.Evidence {
	failed := evidence.Finding{Model: "minimax-regret", Years: 5, Holdout: &evidence.Holdout{RSquared: -0.25}}
	return app.Evidence{Notice: app.Notice, Findings: []app.Finding{{Finding: failed, Grade: "D"}}}
}
func (service) Review(context.Context) (app.Review, error) {
	return app.Review{Notice: app.Notice}, nil
}

func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	here, there := mcp.NewInMemoryTransports()
	server, err := mcpserver.New(service{}, "test").Connect(ctx, there, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, here, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = server.Wait()
	})
	return client
}

func call(t *testing.T, c *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	got, err := c.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	text, err := json.Marshal(got.Content)
	if err != nil {
		t.Fatal(err)
	}
	return string(text), got.IsError
}

func TestEveryToolAnswers(t *testing.T) {
	c := connect(t)
	for tool, test := range map[string]struct {
		args map[string]any
		want string
	}{
		"follow_company":    {map[string]any{"ticker": "EXM", "cik": "42"}, "42"},
		"refresh_data":      {nil, "no answer"},
		"import_prices":     {map[string]any{"ticker": "EXM", "csv": "date,close\n2026-01-02,5\n"}, "changed"},
		"analyse_company":   {map[string]any{"ticker": "EXM"}, app.Notice},
		"compare_companies": {map[string]any{"tickers": []string{"A", "B"}}, app.Notice},
		"show_evidence":     {nil, "-0.25"},
		"review_forecasts":  {nil, app.Notice},
	} {
		if text, failed := call(t, c, tool, test.args); failed || !strings.Contains(text, test.want) {
			t.Errorf("%s: failed = %v, answer %s; want it to contain %q", tool, failed, text, test.want)
		}
	}
	listed, err := c.ListTools(context.Background(), nil)
	if err != nil || len(listed.Tools) != 7 {
		t.Errorf("got %d tools, %v; want 7", len(listed.Tools), err)
	}
}

func TestErrorsReachTheAgent(t *testing.T) {
	if text, failed := call(t, connect(t), "analyse_company", map[string]any{"ticker": "NONE"}); !failed || !strings.Contains(text, "follow it first") {
		t.Errorf("failed = %v, answer %s", failed, text)
	}
}

func TestInstructionsBeginWithTheNotice(t *testing.T) {
	if got := connect(t).InitializeResult().Instructions; !strings.HasPrefix(got, app.Notice) {
		t.Errorf("instructions begin %.80q", got)
	}
}
