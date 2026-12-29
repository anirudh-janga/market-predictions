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
| `cmd/market` | `main` only: build dependencies, start a front end |
| `cmd/study` | Developer tool that runs the registered studies |
| `internal/domain` | Validated value types. Imports nothing from this module |
| `internal/timeline` | Series that can only be read as of a date |
| `internal/series` | Names of the stored series. Sources write under them, others read by them |
| `internal/source/...` | One package per data publisher |
| `internal/catalogue` | List of well-known companies to choose from, shipped with the program |
| `internal/store` | SQLite. No other package sees SQL |
| `internal/volatility` | Describes how much a price moved, as the volatility models need it |
| `internal/stats` | Pure mathematics, no I/O |
| `internal/model`, `internal/backtest`, `internal/evidence` | Forecasting and proof |
| `internal/chance` | Works out how likely a forecast makes gains and losses of a given size |
| `internal/forecast` | Applies what the studies support to a company |
| `internal/verdict` | Settles a forecast or an opinion with the prices that came after it |
| `internal/app` | The service. All use cases live here |
| `internal/agent` | Has Claude Code research a company in the background |
| `internal/research` | Lists the research files that the commands download |
| `internal/tui`, `internal/mcpserver` | Front ends. No business logic |
| `internal/present` | Writes figures as short text for the interface |
| `internal/tree` | Component that draws nested items. Knows nothing about the domain |
| `internal/outline` | Arranges all results as nested items for the terminal interface |
| `internal/compute` | Go client of the Python worker |
| `internal/compute/worker` | Python: numerical calculations on the data in the request, no I/O |
| `internal/compute/worker/pretrained` | Python: forecasts by a published model, in a process of their own. Downloads the model once and does no other I/O |
| `internal/secret` | Keeps the user's token in a file that only they can read |
| `internal/unpack` | Writes files that ship inside the program to disk |
| `internal/uv` | Finds the program uv, or downloads it, to set up Python |
| `plugin` | Skills and MCP settings for Claude Code and Antigravity, in one directory. The program carries a copy of the skills |

Dependencies point one way: front ends → app → everything else → domain.
`golangci-lint` checks this with the rules in [.golangci.yml](.golangci.yml). When you add a
package, check that they cover it.

## Design rules

These are for new code and for code you are reworking. Do not rewrite other code to fit them
in the same pull request.

### One responsibility

- A package, type or function has one reason to change. Say what it does in one sentence
  without "and"; if you cannot, split it. For a package, that sentence is its comment and
  its row in the table above.
- A use case in `app` loads, calls the package that knows the rule, and stores. Formulas,
  thresholds and model choices belong to the package that owns the idea, where they can be
  tested without a store.
- Separate deciding from doing: a function either does I/O or works something out.
- When some methods of a type use only some of its fields, they are a type of their own.

### Data structures

- Choose the data structure before writing the logic. Prefer the one that leaves the fewest
  cases to handle.
- Describe a fixed set of things, such as calculations, in **one table**: a slice
  of structs in which a row holds everything known about one of them. Adding one means adding
  a row. No `switch` on its name elsewhere, and no second list to keep in step.
- Give names and ids a type of their own. A bare `string` must not decide behaviour.
- Keep each fact once and calculate what follows from it.
- Use a slice when order matters and a map only to look things up. Never let the order of a
  map reach a result.
- Structs with exported fields and `json` tags are only for what enters or leaves the
  program, the worker included. Fill them in once and base no rule on them. The saved evidence
  report is the one exception.

### Hiding implementation behind an API

- Export only what another package uses today.
- A caller must not be able to tell which publisher, file format, database or process is
  behind a package. Test for it: could you replace that without editing a caller?
- Only `cmd`, `app` and `research` import `internal/source/...`. Everything else reads
  stored series by the names in `internal/series`.
- Turn text into `domain` types at the edge, in `app` or a source. Inner packages accept and
  return `domain` types or their own.
- Errors are part of the API. Translate an error of a lower package if callers would
  otherwise need to know that package.
- A layer must hide something. Remove one that only passes calls on.

### Patterns

Use the pattern that is already here before bringing in another.

| Need | Pattern | Example |
|---|---|---|
| Reach something outside the program | Adapter behind the consumer's interface | `quotes.Tiingo` behind `app.Exchange` |
| Swap one method for another | Strategy | `model.Model` |
| Add behaviour to any of those | A wrapper with the same interface | None at present |
| Choose from a fixed set | Table of rows | `Models` in `volatility` |
| Limit what a caller can see | A read-only view | `timeline.Reader` |
| Keep and find values | Repository that speaks `domain` | `store.Store` |
| Show state | State, to a pure function, to output | `outline.Build` |
| Connect the parts | Constructor arguments, in `cmd` only | `newService` in `cmd/market` |

- Bring in a pattern or an interface when a second case or a test needs it, not before.
- In Go, do not use singletons, `init` functions, registries that packages add themselves
  to, or packages named `util`, `common` or `helpers`.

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
  `.github/workflows/python.yml`. Go tests start the real worker, so they need `uv`.
- Each calculation is a function from one frozen dataclass to another, registered with
  `@operation`, with a Go method that has the same fields.
- No files, network, clock or hidden randomness. Seeds are part of the input. The one exception is
  the download of a published model, at a fixed revision.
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
- Failed models stay in [docs/EVIDENCE.md](docs/EVIDENCE.md) for ever, marked not supported. Their
  code may be removed once the results are published, with the last commit that had it noted there.
- Stored forecasts are never updated or deleted.

## Privacy and tone

- Store no personal data. Never put a contact address in code, commits or fixtures.
- The "experiment, not financial advice" notice comes first in the README and every UI.
- No day-trading or options-trading features. Options prices are used only to judge how much a
  share may move.
