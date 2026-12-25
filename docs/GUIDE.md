# User guide

> **An experiment, for fun. It is not financial advice and must not be used for financial
> benefit.**

## Install

You need Go 1.27 or later. Calculations also need [uv](https://docs.astral.sh/uv/), which
fetches Python and its packages on first use. If you prefer your own Python 3.12 or later with
numpy, scipy, statsmodels and arch, set `MARKETPRED_PYTHON` to its path. Forecasts work without
either.

    go install github.com/anirudh-janga/market-predictions/cmd/market@latest

Make sure that the `bin` directory of `go env GOPATH` is in your `PATH`.

To install from a checkout of the repository instead, run `make install`. It puts `market` in
`~/.local/bin`; for another directory, use `make install BINDIR=/some/directory`.

The command used to be called `marketpred`. If you have that one, install `market` and delete the
old file. The plugin, the settings and the data directory keep the old name, so your data stays.
If you installed the plugin, update it, because it starts the program by name. If you wrote the
server into an agent's settings yourself, such as `opencode.json`, change the command there to
`market`.

## First forecast

    market follow AAPL --cik 320193
    market refresh
    market analyse AAPL

- The **SEC number** (CIK) is on the company's page at
  [sec.gov](https://www.sec.gov/search-filings). You can leave it out if you set
  `MARKETPRED_SEC_CONTACT` to an address where the SEC can reach you. The address is sent to
  the SEC only and never stored.
- If **prices** cannot be downloaded, import your own file with the columns `date` and
  `close`. Prices should be adjusted for splits, but not for dividends.
  A forecast needs at least two years of prices up to now, and one of the fair-value models
  needs five.

      market import-prices AAPL prices.csv

## The interface

`market` without a command opens it. Everything is in one tree. Details of the selected item
are beside it, or below it in a narrow window.

| Key | Does |
|---|---|
| ↑ ↓ | Move |
| enter | Open or close a branch; on a leaf, read its details |
| esc | Back |
| `a` | Follow a company |
| `u` | Update all data, and keep a forecast of each company that was updated |
| `i` | Import a file of prices for the selected company, and keep a forecast of it |
| `r` | Run the selected item: a calculation, an agent's job, or all calculations for a company, which also keeps a forecast of it |
| `g` | Go to the agents |
| `/` | Find; `n` goes to the next match |
| `q` | Quit |

`●` ready, `◐` working, `○` no data, `✗` failed. Opening the interface keeps no
forecast. The first one kept each day is final, so press `u` before `r`. What
an agent or another terminal stores appears within a few seconds.

## Calculations

    market calculate AAPL             # or us-market
    market calculate AAPL volatility  # one kind
    market notes AAPL                 # what agents noted, with sources
    market opinions AAPL              # what agents concluded

The kinds are returns, volatility, chaos and simulation. They need ten,
five and two years of prices for volatility, chaos and simulation. They describe risk and past behaviour; **no forecast uses them**, because none could be
shown to predict.

## Every day

    market refresh      # new accounts, prices and research data
    market compare      # a forecast for each company, kept for review
    market review       # past forecasts against what happened

The first forecast of each day is kept and can never be changed. The first verdict comes a
year after the first forecast. Add `--json` to any command for use in scripts.

## With an AI agent

The plugin holds four skills: daily refresh, research a company, analyse a company, and explain
the evidence. It starts `market mcp`, whose tools fetch and import data, run calculations, and
keep notes with their source. Everything lands in the same database.

**Research a company** combines the models with the agent's own analysis. The agent fetches
what is missing, such as prices, and stores it. It runs the calculations and the forecast,
reads filings and news, and keeps a written opinion: bearish, neutral or bullish, with reasons.
The opinion stands beside the forecast and never changes it, because no test shows that agents
can predict returns. Like forecasts, opinions are never changed or deleted.

Many sources of prices need an account. The agent asks you if it finds none that works without.

### From the interface

Start tmux, and `market` inside it. Press `g`, open an agent, choose a job and press `r`. You
see the command, and enter starts it in a new window of the same session. The window also gets
settings that are not shown: where the database and Python are and, for OpenCode, the skills
and the MCP server. The agent asks
for permission as it always does: no option to skip that is ever added.

- tmux 3.2 or later is needed. No other terminal is supported.
- Set `MARKETPRED_SEC_CONTACT` before you start tmux if agents should see it. It is not passed
  on, because other programs could read it from the command.
- Agents use your own account with their maker, which may cost money.

### By hand

**Claude Code**

    /plugin install marketpred --marketplace anirudh-janga/market-predictions

**OpenCode**, from a clone of this repository, in `opencode.json`

    {
      "mcp": {"marketpred": {"type": "local", "command": ["market", "mcp"]}},
      "skills": {"paths": ["/path/to/market-predictions/plugin/skills"]}
    }

**Antigravity CLI**, from a clone

    agy plugin install ./plugin

### What was checked

| Agent | Checked | Not checked |
|---|---|---|
| Claude Code | The plugin passes `claude plugin validate --strict` | A whole job |
| OpenCode | It lists the skills and connects to the server | A whole job |
| Antigravity | Nothing: written from its [documentation](https://antigravity.google/docs/build-plugins/) | Everything |

Any other agent that speaks the Model Context Protocol can start `market mcp`.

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
| `MARKETPRED_PYTHON` | A Python with the packages, instead of uv |

To remove everything the program stored, delete the database file and the directories beside it
that start with `worker-`, `plugin-` and `bin-`.
