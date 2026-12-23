# Plan

## What we are building

One Go binary, `marketpred`, with three thin front ends over one service: a Bubble Tea
terminal app, a CLI with JSON output, and an MCP server over stdio. Two plugins (Claude
Code and Antigravity CLI) register that server and add skills.

For a US-listed company it shows the case for and against, price, a fair-value range, and
forecasts of growth relative to the market over 1, 3 and 5 years. Each forecast carries an
evidence grade earned in backtests.

## What the data allows

Checked from a cloud container on 2026-12-22.

| Source | Result | Used for |
|---|---|---|
| Ken French library: US deciles from 1926/1963, regional factors from 1990, breakpoints | Works, through 2026-10 | Main validation; no survivorship bias |
| Shiller `ie_data.xls`, 1871 onwards | Works, but **the last row is 2023-09** | Market-level validation only |
| SEC company facts, with filing dates | Works | Company fundamentals |
| SEC ticker list (`www.sec.gov`) | Refused without a contact in the User-Agent | Ticker lookup when the user supplies one; CIK entry otherwise |
| Nasdaq and Yahoo prices | **No usable response here** | Nasdaq adapter ships untested live; CSV import is the fallback |

Consequences, stated up front:

- Models are proven on **portfolios**, not on individual stocks. Applying a decile result
  to one company is an extrapolation, and the app says so.
- Residual income and P/E fair values have no survivorship-free test data here. They are
  shown as context, graded *untested*, and get no weight in a forecast.

## Design

```
tui   cli   mcpserver          front ends: format and input only
  \    |    /
     app.Service               use cases
  /    |     |      \
source store evidence  model   sources fetch, store persists, evidence grades
         \   |        /
        timeline  stats  chaos
             domain            validated values
```

Two ideas carry most of the weight:

1. **As-of by construction.** An observation holds the date it became public. A
   `timeline.Series` cannot be read directly; `AsOf(date)` returns a view containing only
   what was public then, and models accept only examples built from views.
2. **One forecasting contract.** Every model fits on past examples whose outcomes are
   already known, then predicts a mean and spread. Baselines, chaos models and
   combinations go through the same harness and face the same tests.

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
| 22 | CLI | Every command has `--json`; notice shown |
| 23 | MCP server | Tools listed and called in an in-process test |
| 24 | Terminal app | Keyboard flow tested through `Update`; notice first |
| 25 | Claude Code and Antigravity plugins | Claude plugin validates; Antigravity format cited |
| 26 | User guide and daily routine | A new user can go from clone to forecast |

## Not planned

Releases, hosting, paid data, intraday data, options, portfolio advice.
