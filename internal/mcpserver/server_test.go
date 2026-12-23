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
	return app.Review{Notice: app.Notice, Waiting: 1, Items: []app.Result{
		{Ticker: "EARLY", Status: "waiting"}, {Ticker: "DUE", Status: "judged"},
	}}, nil
}

func connect(t *testing.T, s mcpserver.Service) *mcp.ClientSession {
	t.Helper()
	return connectUntil(context.Background(), t, s)
}

func connectUntil(end context.Context, t *testing.T, s mcpserver.Service) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	here, there := mcp.NewInMemoryTransports()
	server, err := mcpserver.New(end, s, "test").Connect(ctx, there, nil)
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
	c := connect(t, service{})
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
	if text, failed := call(t, connect(t, service{}), "analyse_company", map[string]any{"ticker": "NONE"}); !failed || !strings.Contains(text, "follow it first") {
		t.Errorf("failed = %v, answer %s", failed, text)
	}
}

func TestInstructionsBeginWithTheNotice(t *testing.T) {
	if got := connect(t, service{}).InitializeResult().Instructions; !strings.HasPrefix(got, app.Notice) {
		t.Errorf("instructions begin %.80q", got)
	}
}

// broken is a service whose sources are all down.
type broken struct{ service }

func (broken) Refresh(context.Context) ([]app.Refreshed, error) {
	return []app.Refreshed{{Dataset: "A", Error: "down"}, {Dataset: "B", Error: "also down"}}, errors.New("nothing could be refreshed")
}

func TestTotalFailureNamesEverySource(t *testing.T) {
	if text, failed := call(t, connect(t, broken{}), "refresh_data", nil); !failed || !strings.Contains(text, "also down") {
		t.Errorf("failed = %v, answer %s", failed, text)
	}
}

// slow is a service whose refresh lasts until it is told to stop.
type slow struct {
	service
	started chan struct{}
}

func (s slow) Refresh(ctx context.Context) ([]app.Refreshed, error) {
	close(s.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestInterruptEndsRunningTools(t *testing.T) {
	ctx, interrupt := context.WithCancel(context.Background())
	s := slow{started: make(chan struct{})}
	c := connectUntil(ctx, t, s)
	go func() {
		<-s.started
		interrupt()
	}()
	if text, failed := call(t, c, "refresh_data", nil); !failed || !strings.Contains(text, "canceled") {
		t.Errorf("failed = %v, answer %s", failed, text)
	}
}

func TestReviewListsWaitingForecastsOnlyIfAsked(t *testing.T) {
	c := connect(t, service{})
	if text, _ := call(t, c, "review_forecasts", nil); strings.Contains(text, "EARLY") || !strings.Contains(text, "DUE") {
		t.Errorf("by default: %s", text)
	}
	if text, _ := call(t, c, "review_forecasts", map[string]any{"include_waiting": true}); !strings.Contains(text, "EARLY") {
		t.Errorf("when asked: %s", text)
	}
}
