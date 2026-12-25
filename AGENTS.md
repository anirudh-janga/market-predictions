# Working in this repository

Rules for people and coding agents. The goal is Go that a reviewer can read once and
trust.

## Before you open a pull request

    gofmt -l .                 # prints nothing
    go vet ./...
    golangci-lint run
    claude plugin validate --strict plugin   # if the plugin changed
    go test -race -short ./...
    go test ./internal/evidence   # the full procedure, over a minute

- One story from [docs/PLAN.md](docs/PLAN.md) per pull request, under about 400 changed
  lines excluding generated files and fixtures.
- Review the diff before merging. Post the findings on the pull request, marked blocking
  or non-blocking, with how each was resolved. Fix every blocking one. Say who reviewed.

## Layout

| Path | Holds |
|---|---|
| `cmd/market` | `main` only: build dependencies, run the CLI |
| `cmd/study` | Developer tool that runs the registered studies |
| `internal/domain` | Validated value types. Imports nothing from this module |
| `internal/timeline` | Series that can only be read as of a date |
| `internal/source/...` | One package per data publisher |
| `internal/catalogue` | List of well-known companies to choose from, shipped with the program |
| `internal/store` | SQLite. No other package sees SQL |
| `internal/stats`, `internal/chaos` | Pure mathematics, no I/O |
| `internal/model`, `internal/backtest`, `internal/evidence` | Forecasting and proof |
| `internal/app` | The service. All use cases live here |
| `internal/cli`, `internal/tui`, `internal/mcpserver` | Front ends. No business logic |
| `internal/present` | Plain-text layout shared by the front ends |
| `internal/tree` | Component that draws nested items. Knows nothing about the domain |
| `internal/outline` | Arranges all results as nested items for the terminal interface |
| `internal/compute` | Go client of the Python worker |
| `internal/compute/worker` | Python: numerical calculations on the data in the request, no I/O |
| `internal/agents` | Starts AI agents in tmux windows. No other terminal is supported |
| `internal/unpack` | Writes files that ship inside the program to disk |
| `plugin` | Skills and MCP settings for Claude Code and Antigravity, in one directory |

Dependencies point one way: front ends → app → everything else → domain.

## Go rules

- **Make invalid states unrepresentable.** Structs have unexported fields and a
  constructor that returns an error. Do not add a setter. A function that receives a
  `domain.Ticker` does not check it again.
- **Interfaces belong to the consumer**, are small, and are declared where they are used.
  Constructors return concrete types.
- **Hide representation.** Do not return internal slices or maps; return a copy or offer
  a method.
- **Keep control flow flat.** Return early. No callbacks inside callbacks; prefer a named
  method, a loop or an iterator. At most three levels of indentation.
- Wrap errors with context: `fmt.Errorf("load prices for %s: %w", t, err)`. Export a
  sentinel error only when a caller branches on it.
- `context.Context` is the first parameter of anything that does I/O. Do not store it.
- Take the clock, the HTTP client and random seeds as parameters. No package state.
- Comments say why, not what. Every exported name has a doc comment.
- Prefer the standard library. A new dependency needs a sentence in the pull request.
- No cgo.

## Python rules

- Python 3.12 or later, checked with `ruff` and strict `mypy`. The commands are in
  `.github/workflows/python.yml`. Go tests start the real worker, so they need `uv`. Those of
  the agent launcher start a real `tmux`.
- Each calculation is a function from one frozen dataclass to another, registered with
  `@operation`, with a Go method that has the same fields.
- No files, network, clock or hidden randomness. Seeds are part of the input.
- Refuse bad input with `InputError`, in words a user understands.

## Tests

- Table tests on behaviour through the exported API. Prefer a type that cannot be wrong
  over a test that it is not.
- Estimators are tested against processes whose answer is known.
- No network in tests; use `httptest` and small fixtures. Never commit a full dataset.

## Rules that protect the evidence

- Historical data reaches a model only through `timeline` as-of views. Never pass a full
  series to a model.
- [docs/PREREGISTRATION.md](docs/PREREGISTRATION.md) fixes hypotheses, metrics and
  thresholds. Never change one after seeing a result. New ideas get a new dated entry and
  count towards multiple testing.
- The holdout is run once per registered model. Never tune on it.
- Failed models stay in the code and the report, marked not supported.
- Stored forecasts are never updated or deleted.

## Privacy and tone

- Store no personal data. Never put a contact address in code, commits or fixtures.
- The "experiment, not financial advice" notice comes first in the README and every UI.
- No day-trading, options or call-trading features.
