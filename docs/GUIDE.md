# User guide

> **An experiment, for fun. It is not financial advice and must not be used for financial
> benefit.**

## Install

You need Go 1.27 or later. No other software is required.

    go install github.com/anirudh-janga/market-predictions/cmd/marketpred@latest

Make sure that the `bin` directory of `go env GOPATH` is in your `PATH`.

## First forecast

    marketpred follow AAPL --cik 320193
    marketpred refresh
    marketpred analyse AAPL

- The **SEC number** (CIK) is on the company's page at
  [sec.gov](https://www.sec.gov/search-filings). You can leave it out if you set
  `MARKETPRED_SEC_CONTACT` to an address where the SEC can reach you. The address is sent to
  the SEC only and never stored.
- If **prices** cannot be downloaded, import your own file with the columns `date` and
  `close`. Prices should be adjusted for splits, but not for dividends.
  A forecast needs at least two years of prices up to now, and one of the fair-value models
  needs five.

      marketpred import-prices AAPL prices.csv

`marketpred` without a command opens the terminal interface. The keys are shown at the bottom.

## Every day

    marketpred refresh      # new accounts, prices and research data
    marketpred compare      # a forecast for each company, kept for review
    marketpred review       # past forecasts against what happened

The first forecast of each day is kept and can never be changed. The first verdict comes a
year after the first forecast. Add `--json` to any command for use in scripts.

## With an AI agent

The `plugin` directory works with two agents. It holds three skills (daily refresh, analyse a
company, explain the evidence) and starts `marketpred mcp`, which offers the same use cases as
tools. Install `marketpred` first.

**Claude Code**

    /plugin install marketpred --marketplace anirudh-janga/market-predictions

**Antigravity CLI**, from a clone of this repository

    agy plugin validate ./plugin
    agy plugin install ./plugin

The Claude Code plugin passes `claude plugin validate --strict`. The Antigravity plugin
follows the [published format](https://antigravity.google/docs/build-plugins/) but **has not
been tried**, because its command line was not available during development.

Any other agent that speaks the Model Context Protocol can start `marketpred mcp`.

## Reading a forecast

- **Lean** counts only models that the tests support. At present that is none, so it is
  neutral for every company. The lean of unproven models is shown apart.
- **Range** holds the outcome with the probability shown, if the assumptions hold. Returns
  include dividends and are after inflation.
- **Grades** run from A, strong, to D, not supported. See [the evidence](EVIDENCE.md).
- **Fair value** comes from models that were never tested here.
- **Compare** orders by the chance of a gain. While no model is supported, that order only
  shows whose shares have been steadier.

## Limits

- US-listed companies that file under US accounting rules. Companies with several classes of
  shares may lack a share count, and then cannot be fully analysed.
- The research covers US portfolios. The idea was to look at companies worldwide, but free
  accounts and prices of enough quality were found only for the US.
- The tests were of portfolios. How much of an effect one company keeps is a judgement.
- After a split, figures per share can be wrong until the next filing.
- Downloads from Nasdaq were tested only against a local copy: it did not answer during
  development.
- Shiller's file ended in September 2023 when last checked, so what depends on it is old.

## Settings

| Variable | Meaning |
|---|---|
| `MARKETPRED_DB` | Where the database is. Otherwise in your configuration directory |
| `MARKETPRED_SEC_CONTACT` | Contact address for the SEC, optional |

To remove everything the program stored, delete the database file.
