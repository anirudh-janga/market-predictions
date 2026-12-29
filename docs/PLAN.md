# Plan

## What we are building

One Go binary, `market`, with two thin front ends over one service: a Bubble Tea
terminal app for people and an MCP server over stdio for agents. Two plugins (Claude
Code and Antigravity CLI) register that server and add skills.

For a US-listed company it shows the case for and against, price, a fair-value range, and
forecasts of growth relative to the market over one month and one quarter. Each forecast carries an
evidence grade earned in backtests.

## What the data allows

Checked from a cloud container on 2026-12-22.

| Source | Result | Used for |
|---|---|---|
| Ken French library: US deciles from 1926/1963, regional factors from 1990, breakpoints | Works, through 2026-10 | Main validation; no survivorship bias. Only the returns of the market and of industries are still used |
| Shiller `ie_data.xls`, 1871 onwards | Works, but **the last row is 2023-09** | Market-level validation; no longer used |
| SEC company facts, with filing dates | Works | Company fundamentals |
| SEC ticker list (`www.sec.gov`) | Refused without a contact in the User-Agent | Ticker lookup when the user supplies one; CIK entry otherwise |
| Nasdaq and Yahoo prices | **No usable response here**; on 2026-12-25 all of nasdaq.com still dropped the connection | The Nasdaq adapter is gone, as it failed on the user's own computer too. CSV import was tried with ten years of real IBM prices |
| Tiingo prices, documented | Answers here; a wrong token is refused | Prices. Needs the user's free token, so real prices were not yet downloaded |
| Stooq | Checks for a browser | Not used |

Consequences, stated up front:

- Models are proven on **portfolios**, not on individual stocks. Applying a result of industries
  to one company is an extrapolation, and the app says so.
- Residual income and P/E fair values have no survivorship-free test data here. They are
  shown as context, graded *untested*, and get no weight in a forecast.

## Design

```
  tui     mcpserver            front ends: format and input only
     \    /
     app.Service               use cases
  /    |     |      \
source store evidence  model   sources fetch, store persists, evidence grades
         \   |        /
        timeline  stats
             domain            validated values
```

Two ideas carry most of the weight:

1. **As-of by construction.** An observation holds the date it became public. A
   `timeline.Series` cannot be read directly; `AsOf(date)` returns a view containing only
   what was public then, and models accept only examples built from views.
2. **One forecasting contract.** Every model fits on past examples whose outcomes are
   already known, then predicts a mean and spread. Baselines and
   models go through the same harness and face the same tests.

### Why SQLite and not DuckDB

DuckDB is faster at scanning many millions of rows. This app holds a few hundred thousand,
does its mathematics in Go, and mostly makes small daily writes and lookups by key. DuckDB's
Go driver also needs cgo, which broke deployment of an earlier version. Storage sits behind
`internal/store`, so this can be revisited, for example if daily prices for thousands of
companies are added. For ad-hoc analysis DuckDB can attach the SQLite file directly.

## Stories

All are done. Each is one pull request, or a few where it grew. "Done" always includes the checks in AGENTS.md.

| # | Story | Accepted when |
|---|---|---|
| 1 | Plan, AGENTS.md, README | Notice comes first; rules are concrete |
| 2 | Go module, CI, domain types | CI runs format, vet, lint and race tests; invalid values cannot be built |
| 3 | Pre-registration | Hypotheses, splits, metrics and thresholds merged before any backtest code |
| 4 | As-of timeline | A test shows a value published later is absent from an earlier view |
| 5 | Ken French source | Parses monthly tables and breakpoints; missing codes never become returns |
| 6 | Shiller source | Earnings carry a publication lag; CAPE computed only from public data |
| 7 | SQLite store | Migrations; repeat import changes nothing; revisions append |
| 8 | Statistics: regression, HAC, block bootstrap, Holm | Match known answers |
| 9 | Backtest-overfitting statistics: deflated Sharpe, PBO, calibration | Noise strategies are not rewarded |
| 10 | Chaos estimators and surrogates | Logistic-map Lyapunov near ln 2; fractional-noise Hurst recovered |
| 11 | Mean reversion with bias correction and unit-root test | Random walk is not called reverting |
| 12 | Model contract, baselines, premium and regression models | Nested tuning uses training data only |
| 13 | Walk-forward harness | Purge and embargo tested; random data shows no skill |
| 14 | Regime and nearest-neighbour models | Neighbour model predicts a chaotic map, not noise |
| 15 | Game-theory combinations and crowding | Regret bound holds on adversarial losses |
| 16 | Study definitions and evidence grades | Grades follow the registered rules exactly |
| 17 | Run the study; publish the evidence report | Development, then holdout once; failures listed |
| 18 | SEC fundamentals | Values chosen by `filed` date; shares as reported at the time |
| 19 | Prices: Nasdaq adapter and CSV import | Idempotent; split adjustment explicit |
| 20 | Company analysis: scores, fair value, forecast | Unsupported models contribute nothing |
| 21 | Service and forecast ledger | Forecasts immutable; scored once after the horizon |
| 22 | CLI (removed on 2026-12-27) | Every command has `--json`; notice shown |
| 23 | MCP server | Tools listed and called in an in-process test |
| 24 | Terminal app | Keyboard flow tested through `Update`; notice first |
| 25 | Claude Code and Antigravity plugins | Claude plugin validates; Antigravity format cited |
| 26 | User guide and daily routine | A new user can go from clone to forecast |

## Part two: Python calculations, agent tools, one-screen interface

Asked for by the owner on 2026-12-23. All stories are done except 40, which was dropped for the
reason given below. Story 46 was asked for on 2026-12-25 and
story 49 on 2026-12-27.

### Calculations in Python

Go has `gonum` for linear algebra and distributions, and that was enough for the study. It has
no match for `scipy`, `statsmodels` and `arch`: volatility models, robust regressions and unit
root tests would have to be written by hand. So the mathematics moves to Python, and Go keeps
data, rules and front ends.

```
front ends → app → compute (Go) ──one JSON object per line──→ worker (Python)
                     │                stdin / stdout            numpy, scipy,
                   store                                        statsmodels, arch
```

- **One process, one format.** Go starts the worker when first needed and stops it at the end.
  Each request and each response is one line of JSON.

  | Request | |
  |---|---|
  | `protocol` | Version, 1. The worker refuses others |
  | `id` | Repeated in the response |
  | `op` | Name of the calculation |
  | `input` | Object, different for each calculation |

  | Response | |
  |---|---|
  | `id` | Of the request |
  | `output` | Object, on success |
  | `error` | `{kind, message}` instead. `kind` is `input` or `internal` |

- **Typed on both sides.** Each calculation has a Go struct and a Python dataclass for its input
  and its output. Both reject unknown fields, missing fields and numbers that are not finite.
  A test compares the two sides field by field.
- **The worker sees only what it is given.** It has no database and no network code. Go cuts
  the data as of a date first, so the rule against looking ahead stays in one place.
- **Repeatable.** Seeds are part of the input. Results are stored with the input's hash and the
  worker's version.
- **Installing.** The scripts are inside the Go program. `uv` fetches the exact packages on
  first use, or `MARKETPRED_PYTHON` names a Python that has them. Without either, everything
  that needs no calculation still works, and the program says what is missing.

### The published evidence stays as it is

The Go models that produced [the evidence](EVIDENCE.md) stay in the code, unchanged. The Python
version of a calculation is used for forecasts only after it gives the same numbers on the
development data. The holdout is not run again for this. New models get a new dated entry in
the registration before they are run, and count towards multiple testing.

**Outcome.** Volatility models, simulations, chaos measures and return statistics run in Python.
The volatility model failed its registered tests like the others, so no forecast uses it. Chaos
measures, and statistics that nothing used, were removed from the worker on 2026-12-29. The
forecasts themselves stay in Go. What they calculate is light: averages, ranges and two small
regressions. Moving them would gain nothing in method, and every forecast would then need
Python. Only the reversion regression was compared with its Python version, and it agreed; equal
forecasts were not shown. If a Python model ever passes its tests, forecasts
will call the worker for it.

### One-screen interface

```
╭──────────────────────────────────────────────────────────────╮
│ An experiment, for fun. Not financial advice; ... · n folds  │
╰──────────────────────────────────────────────────────────────╯
1 My stocks 2 · 2 Catalog · 3 Past forecasts · 4 Evidence · 5 Data
● data updated today · ● worker ready

▌ ▾ ● IBM · INTERNATIONAL BUSINESS MACHINES CORP
▌   neutral · an agent's view of 2026-12-28, untested
▌   $281.79 · $266.3 billion
  ├─ ▸ Fair value · not tested
  └─ ▸ Limits

  ▸ ◐ NVDA · NVIDIA CORP
    being analysed

enter open/close · / filter · g agent · r analyse · x remove · ? keys · q quit
```

- One flow: add a stock from the catalog, let it be analysed, open it. Adding starts the
  download, the calculations and the prediction. Work that is asked for meanwhile waits its turn.
- A stock opens in place, and has everything about it: prediction, models with their evidence,
  fair value, risk, calculations, findings of agents, data and limits. There are no separate pages.
- A stock is analysed as soon as it is followed, whoever followed it.
- Each tab is a view of its own, and keeps what is open and selected in it.
- Status: `●` ready, `◐` working, `○` no data, `✗` failed. Never by colour alone.
- The look follows career-os, another terminal program of the owner: a bar marks the selected item,
  thin lines join what belongs together, and greys with one accent leave colour for what went
  well or wrong. All colours are in one file, for dark and for light terminals.
- The tree is a component of its own that knows nothing about companies.

### Agent runs in tmux (removed)

**Outcome.** Built, then removed on 2026-12-27. Agents and the program exchange data through the
MCP tools alone, and the user starts the agent. The design was:

The interface can start an AI agent in a new window of the tmux session it runs in. The agent
follows one of the plugin's skills and stores what it finds through the MCP tools, so the
interface shows it as soon as it is in the database.

- **Agents:** Claude Code, OpenCode and Antigravity CLI. Those that are not installed are
  shown with the reason.
- **Jobs:** each skill of the plugin, for one company or all. The user picks the agent, then
  the job, and sees the command before it starts.
- **Safe by default.** The command is passed as separate words, never through a shell. No
  option that skips the agent's own permission questions is ever added.
- **Same data.** The window gets the path of the database in use. The contact address for the
  SEC is not put on a command line, where other programs could read it.
- **tmux only.** No other terminal is supported. Outside tmux the option is shown as not
  available, with the reason.
- **Origin.** Data that an agent stores is marked with where it came from. It never replaces
  figures from the SEC or the research publishers.

### Agent analysis from the interface

Added on 2026-12-28 at the user's request: everything else runs by itself, and an agent's
analysis is what the user starts.

- **A background process, no window.** `g` on a stock runs Claude Code on the research skill.
  The stock shows what the agent is doing. `g` again stops it, and it ends with the program.
- **Same data path.** The agent stores what it finds through the MCP tools alone. The program
  reads the process only to tell what it is doing and why it failed.
- **Little within reach.** Nobody answers its questions, and web pages can carry instructions. So
  it has web search, web pages and this program's tools: no shell, no files, none of the user's
  other connections. It cannot import prices, because it sees pages only as retold by a model.
- **Limits.** One agent per stock, thirty minutes at most. A run without an opinion counts as
  failed, and its last words say why.

### Stories

| # | Story | Accepted when |
|---|---|---|
| 27 | This plan | Protocol, screen and evidence rules are concrete |
| 28 | Worker and Go client | Calls, errors, a crash, a timeout and an interrupt are tested against the real worker |
| 29 | Python checks in CI | Format, lint, types and tests run; package versions are locked |
| 30 | Statistics in Python | Same results as Go: regression with robust errors, reversion, unit root |
| 31 | Chaos measures in Python | Same results as Go: entropy, long memory, neighbours, surrogates |
| 32 | Registration of new models | Volatility model and simulation entered with thresholds before any run |
| 33 | Volatility model and simulation | Recover the known parameters of simulated data |
| 34 | Development run of the new models | Every result published, failures included |
| 35 | Calculations in the service | List, run and store; input hash and worker version kept |
| 36 | Agent tools: ingest | Prices from a file or rows; findings as notes with their source. Accounts come from the SEC alone, because figures from an agent could not be checked |
| 37 | Agent tools: calculate | List and run calculations, read results |
| 38 | Tree component | Opening, closing, moving, scrolling and tall items tested alone |
| 39 | One-screen interface | Tree, details, status line and shortcuts; works at 80 by 24 |
| 40 | Forecasts through Python (dropped) | Same forecasts as Go to a stated tolerance; model version raised |
| 41 | Plugin for OpenCode as well | One set of skills for the three agents; each format checked with its own program where available |
| 42 | tmux launcher (removed) | Builds the right command for each agent; tested against a real tmux server |
| 43 | Starting agents from the interface (removed) | Pick agent, job and company; new results appear without a restart |
| 44 | Command line and guide | Cover calculations, ingestion and agent runs |
| 45 | Last result per source | "Data" in the tree shows it, with the day of the last update, also after a restart |
| 46 | Browse companies, technology first | Listed by group in the tree; one key follows the selected one; every number and ticker checked with the SEC |
| 47 | Research by an agent | A skill for one company fetches missing data and runs the models. The agent's opinion is kept beside the forecast, dated, marked untested, and used by no forecast |
| 48 | Status line for data and worker | It says how old the data is and whether the worker can calculate, without starting it |
| 49 | Catalog, analysis, page | One key adds a stock and analyses it; its prediction and analysis are on one page; a stock can be removed without losing its past forecasts |
| 50 | Progress of running work | Bars show how many downloads, calculations and predictions have ended and which run now; items being worked on move |
| 51 | Live screens | Results, downloads and findings of agents show as they come in, without a key press |
| 52 | Automatic updates | While open, the app brings every stock and the US market up to date once a day, and tries again hourly what failed |
| 53 | Agent analysis from the interface | One key starts Claude Code in the background on a stock; the stock shows what it is doing, then its opinion or why there is none; it can be stopped and does not outlive the program |
| 54 | Details in the tree | Everything about a stock, and any other item, opens below it in the tree; long text can be scrolled; there is no separate page |
| 55 | Prices from a documented service | The user pastes a free token once, in the interface; it is checked, kept in a file only they can read, and shown nowhere; prices are adjusted for splits only |
| 56 | Python without a step by the user | Without uv, the program downloads a fixed version of it, checks its hash and uses that; the calculations then run |
| 57 | No chaos measures on stocks | They are gone from the interface, the agents' tools and the worker, with the statistics that nothing used; forecasts are the same as before; the code behind the published evidence stays |
| 58 | Registration at one month and one quarter | Horizons, a volatility study and its use are fixed before any result |
| 59 | Forecasts up to a quarter | One month and one quarter replace one, three and five years everywhere; forecasts kept before stay readable and are still judged |
| 60 | Tests at the new horizons | Every result published, failures included; the holdout is run once |
| 61 | Range from recent movements | A company's range uses the volatility model that passed, or the average if none did |
| 62 | Score of past forecasts | Each forecast records its method and version; the record compares versions and the plain average on the same prices |
| 63 | One outlook, three months ahead | A stock shows the prediction for a quarter alone; the one for a month is saved and scored |
| 64 | Failed models removed | Market timing, combinations, crowding, chaos measures and GARCH on stocks are gone, with the downloads only they used; their results stay in the evidence; forecasts are the same as before |
| 65 | Stocks without unproven models | A stock no longer shows what failed models claim, nor a lean; forecasts are the same as before |
| 66 | Studies of premiums removed | The code and downloads of the six company-picking models are gone; their results stay in the evidence; forecasts are the same as before |
| 67 | Registration of a weighted blend with Chronos-3 | Inputs, weights, the tests and the rule for using the blend are fixed before any result |
| 68 | Chronos-3 in Python | It runs in a process of its own at a fixed revision; its forecast for one series does not depend on the others; without it, everything else works |
| 69 | Test of the blend | Results published, also if it fails; months that Chronos-3 cannot have seen are shown alone |
| 70 | Blend in the forecasts | Any number of methods; each one's own number is saved; the range uses the blend only if it passed |
| 71 | Weights from the record | Weights follow the registered formula from judged forecasts, and are shown |
| 72 | Registration of options prices as a method | Data, correction, tests and the rule for the starting weight are fixed before any result |
| 73 | Test of options prices | Every result published, also if it fails; the starting weight follows from the rule |
| 74 | Options prices from a documented service (dropped: story 73 found no good evidence) | The user pastes a free token once, as for share prices; implied volatility is kept by day; without it, everything else works |
| 75 | Options prices in the forecasts (dropped, as 74) | The method enters the blend with its starting weight, and its number is saved and scored |
| 76 | Chances instead of a range | Every outlook shows the chances of a gain, a loss and a move over 10%; the range is saved but not shown; past forecasts show how often each chance came true |
| 77 | One word for each stock | A stock shows bullish, neutral or bearish: the newest view of an agent, with its date, marked untested; neutral without one or after a quarter; the chances show once it is open |
| 78 | Record of the agents' views | Every opinion is settled with the price a quarter later; past forecasts compare bullish, neutral and bearish ones |
| 79 | Tree in the look of career-os | A bar beside the selected item, guide lines, bold names, one accent; readable without colour and on light and dark terminals |
| 80 | Header and key help in the look of career-os | The program and its health on one line; tabs with counts, the current one marked without colour; one line of keys for what is selected, and `?` for all |
| 81 | Filter | `/` narrows the current tab with each letter typed, also to items inside closed ones; each tab keeps its own filter |
| 82 | Notice as a banner | A box sets the notice apart; one key folds it to a line that still says "Not financial advice"; each start shows it in full |
| 83 | Status under the tabs | The health of the data and the worker shows below the tabs, not above them |

## Not planned

Releases, hosting, paid data, intraday data, trading options, portfolio advice.
