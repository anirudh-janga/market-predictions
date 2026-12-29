// Package mcpserver offers the program's use cases to AI agents over the Model Context
// Protocol.
package mcpserver

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/anirudh-janga/market-predictions/internal/app"
)

// Service is what the tools need.
type Service interface {
	Follow(ctx context.Context, ticker, cik string) (app.Company, error)
	Companies(ctx context.Context) ([]app.Company, error)
	Refresh(ctx context.Context) ([]app.Refreshed, error)
	ImportPrices(ctx context.Context, ticker string, csv io.Reader) (int, error)
	Analyse(ctx context.Context, ticker string) (app.Analysis, error)
	Compare(ctx context.Context, tickers ...string) (app.Comparison, error)
	Evidence() app.Evidence
	Review(ctx context.Context) (app.Review, error)
	Kinds() []app.Kind
	CalculateAll(ctx context.Context, subject string, kinds ...string) (done []app.Calculation, failed []string)
	Calculations(ctx context.Context, subject string) ([]app.Calculation, error)
	AddNote(ctx context.Context, subject, text, source string) (bool, error)
	Notes(ctx context.Context, subject string) ([]app.Note, error)
	AddOpinion(ctx context.Context, ticker, lean, text, author string) (bool, error)
}

const instructions = app.Notice + `

Forecasts how US-listed companies may do over the next quarter. The outlook for 3 months is the main one; the one for 1 month is kept to learn sooner. No model here has
been shown to predict returns, unless show_evidence says otherwise. When you pass a result
on, say so, give the chances of a gain, of a loss, and of gaining or losing over 10%, and repeat
the caveats. Give the range only if asked. Do not present a result as a reason to buy or sell.

Usual order: follow_company once, refresh_data at most once a day, then analyse_company or
compare_companies. If refresh_data reports no prices, download closing prices from a source
that allows it, or ask the user for a CSV file, and pass the file's path to import_prices_file.
Do not make prices up.

list_calculations and run_calculations cover the average return and simulations. add_note keeps what you found elsewhere, with its source, and add_opinion your own
conclusion. None of them changes a forecast.`

// New returns a server with one tool for each use case. Ending the context ends any that
// is running.
func New(ctx context.Context, s Service, version string) *mcp.Server {
	server := mcp.NewServer(
		&mcp.Implementation{Name: "marketpred", Title: "Market predictions", Version: version},
		&mcp.ServerOptions{Instructions: instructions},
	)
	server.AddReceivingMiddleware(endWith(ctx))
	t := tools{s}
	mcp.AddTool(server, &mcp.Tool{
		Name:        "follow_company",
		Description: "Start following a US-listed company. Needed once before it can be refreshed or analysed.",
		Annotations: adds(true),
	}, t.follow)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_companies",
		Description: "List the companies followed, without forecasting them.",
		Annotations: reads(),
	}, t.companies)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "refresh_data",
		Description: "Download new research data, and accounts and prices of every followed company. May take a minute. Sources that failed are named in the result.",
		Annotations: adds(true),
	}, t.refresh)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "import_prices",
		Description: "Store daily closing prices of a followed company from CSV text, for when they cannot be downloaded. Replaces stored prices of the same days, and rescales older ones if the new prices show a split. Use only real prices, from the user or downloaded from a source that allows it.",
		Annotations: replaces(),
	}, t.importPrices)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "analyse_company",
		Description: "Forecast a followed company over one month and one quarter: chances of gains and losses, fair value, risk and caveats. The first forecast of a day is kept for review.",
		Annotations: adds(false),
	}, t.analyse)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "compare_companies",
		Description: "Analyse several followed companies, or all of them, side by side. Read ordered_by before drawing any conclusion from the order.",
		Annotations: adds(false),
	}, t.compare)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "show_evidence",
		Description: "Show how every model did when tested on history, failures included. Grades run from A, strong, to D, not supported.",
		Annotations: reads(),
	}, t.evidence)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "review_forecasts",
		Description: "Compare past forecasts with what happened since, and the methods behind them with the plain average. Lists those that are due, and only counts the ones still waiting unless asked.",
		Annotations: reads(),
	}, t.review)
	t.addResearch(server)
	return server
}

// adds marks a tool that stores data but never destroys any.
func adds(openWorld bool) *mcp.ToolAnnotations {
	destroys := false
	return &mcp.ToolAnnotations{DestructiveHint: &destroys, IdempotentHint: true, OpenWorldHint: &openWorld}
}

// replaces marks a tool that can overwrite stored data.
func replaces() *mcp.ToolAnnotations {
	destroys, openWorld := true, false
	return &mcp.ToolAnnotations{DestructiveHint: &destroys, IdempotentHint: true, OpenWorldHint: &openWorld}
}

func reads() *mcp.ToolAnnotations {
	openWorld := false
	return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &openWorld}
}

// endWith cancels requests when the context ends, which the library does not do itself.
func endWith(ctx context.Context) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(request context.Context, method string, req mcp.Request) (mcp.Result, error) {
			request, cancel := context.WithCancel(request)
			defer cancel()
			defer context.AfterFunc(ctx, cancel)()
			return next(request, method, req)
		}
	}
}

// tools adapts the service to the protocol. An error becomes a result the agent can read.
type tools struct{ service Service }

type nothing struct{}

type followInput struct {
	Ticker string `json:"ticker" jsonschema:"ticker symbol, such as AAPL"`
	CIK    string `json:"cik,omitempty" jsonschema:"number the SEC gave the company, such as 320193; needed unless the user has set MARKETPRED_SEC_CONTACT"`
}

func (t tools) follow(ctx context.Context, _ *mcp.CallToolRequest, in followInput) (*mcp.CallToolResult, app.Company, error) {
	c, err := t.service.Follow(ctx, in.Ticker, in.CIK)
	return nil, c, err
}

type companiesOutput struct {
	Companies []app.Company `json:"companies"`
}

func (t tools) companies(ctx context.Context, _ *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, companiesOutput, error) {
	all, err := t.service.Companies(ctx)
	return nil, companiesOutput{all}, err
}

type refreshOutput struct {
	Sources []app.Refreshed `json:"sources"`
}

func (t tools) refresh(ctx context.Context, _ *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, refreshOutput, error) {
	done, err := t.service.Refresh(ctx)
	if err == nil {
		return nil, refreshOutput{done}, nil
	}
	for _, r := range done { // usually every source failed; the agent should see how
		err = fmt.Errorf("%w\n%s: %s", err, r.Dataset, r.Error)
	}
	return nil, refreshOutput{}, err
}

type pricesInput struct {
	Ticker string `json:"ticker" jsonschema:"ticker symbol of a followed company"`
	CSV    string `json:"csv" jsonschema:"CSV text with the columns date (YYYY-MM-DD) and close, adjusted for splits but not for dividends"`
}

type pricesOutput struct {
	Changed int `json:"changed" jsonschema:"number of prices that were new or different"`
}

func (t tools) importPrices(ctx context.Context, _ *mcp.CallToolRequest, in pricesInput) (*mcp.CallToolResult, pricesOutput, error) {
	n, err := t.service.ImportPrices(ctx, in.Ticker, strings.NewReader(in.CSV))
	return nil, pricesOutput{n}, err
}

type analyseInput struct {
	Ticker string `json:"ticker" jsonschema:"ticker symbol of a followed company"`
}

func (t tools) analyse(ctx context.Context, _ *mcp.CallToolRequest, in analyseInput) (*mcp.CallToolResult, app.Analysis, error) {
	a, err := t.service.Analyse(ctx, in.Ticker)
	return nil, a, err
}

type compareInput struct {
	Tickers []string `json:"tickers,omitempty" jsonschema:"ticker symbols; leave out for every followed company"`
}

func (t tools) compare(ctx context.Context, _ *mcp.CallToolRequest, in compareInput) (*mcp.CallToolResult, app.Comparison, error) {
	c, err := t.service.Compare(ctx, in.Tickers...)
	return nil, c, err
}

// evidenceOutput leaves out the finer measurements, which would fill an agent's context.
type evidenceOutput struct {
	Notice    string   `json:"notice"`
	Summary   string   `json:"summary"`
	Structure string   `json:"nonlinear_structure"`
	Tests     []tested `json:"tests"`
}

type tested struct {
	Model   string   `json:"model"`
	Horizon string   `json:"horizon"`
	Grade   string   `json:"grade"`
	Meaning string   `json:"meaning"`
	Before  float64  `json:"r_squared_to_2006" jsonschema:"share of the baseline's squared error removed while developing; below zero is worse than the baseline"`
	Since   *float64 `json:"r_squared_since,omitempty" jsonschema:"the same on the data held back"`
}

func (t tools) evidence(_ context.Context, _ *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, evidenceOutput, error) {
	e := t.service.Evidence()
	out := evidenceOutput{Notice: e.Notice, Summary: e.Summary, Structure: e.Structure}
	for _, f := range e.Findings {
		row := tested{Model: f.Model, Horizon: f.Horizon, Grade: f.Grade, Meaning: f.GradeText, Before: f.Development.RSquared}
		if f.Holdout != nil {
			row.Since = &f.Holdout.RSquared
		}
		out.Tests = append(out.Tests, row)
	}
	return nil, out, nil
}

type reviewInput struct {
	Waiting bool `json:"include_waiting,omitempty" jsonschema:"also list forecasts whose time has not come; there can be thousands"`
}

func (t tools) review(ctx context.Context, _ *mcp.CallToolRequest, in reviewInput) (*mcp.CallToolResult, app.Review, error) {
	r, err := t.service.Review(ctx)
	if !in.Waiting {
		r.Items = slices.DeleteFunc(r.Items, app.Result.Waiting)
	}
	return nil, r, err
}
