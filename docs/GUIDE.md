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

The plugin starts the program by name, so update it too if you installed it:

- **Claude Code**: run both commands, then restart it. Without the first, the second finds
  nothing new.

      claude plugin marketplace update market-predictions
      claude plugin update marketpred@market-predictions

- **Antigravity CLI**: update your clone and run `agy plugin install ./plugin` in it again.

If you wrote the server into an agent's settings yourself, such as `opencode.json`, change the
command there to `market`.

## First forecast

1. Run `market`. It opens the interface, where you do everything.
2. Press `a`, type `AAPL 320193` and press enter. This follows Apple, by its ticker and SEC number.
   Or choose a company under **Browse companies** and press `a`.
3. Press `u`. This downloads the data and keeps a forecast.
4. Open **Companies**, then the company, and press `d` on any item to read it in full.

- The **SEC number** (CIK) is on the company's page at
  [sec.gov](https://www.sec.gov/search-filings). You can leave it out if you set
  `MARKETPRED_SEC_CONTACT` to an address where the SEC can reach you. The address is sent to
  the SEC only and never stored.
- If **prices** cannot be downloaded, import your own file with the columns `date` and
  `close`. Prices should be adjusted for splits, but not for dividends.
  A forecast needs at least two years of prices up to now, and one of the fair-value models
  needs five. Select the company, press `i` and type the file's path.

  Nasdaq may refuse to answer: it dropped every connection from the cloud machines used for
  development. In a browser, the "Historical Data" page of a share on
  [nasdaq.com](https://www.nasdaq.com/market-activity/stocks/aapl/historical) offers a CSV
  file, whose format the import reads.

## The interface

`market` opens it. Everything is in one tree. Press `d` to read
the details of the selected item, and `d` again to go back to the tree.

| Key | Does |
|---|---|
| ↑ ↓ | Move |
| enter | Open or close a branch; on a leaf, read its details |
| `d` | Show the details of the selected item, or go back to the tree |
| esc | Back |
| `a` | Follow the company selected under Browse companies; elsewhere, type which |
| `u` | Update all data, and keep a forecast of each company that was updated |
| `i` | Import a file of prices for the selected company, and keep a forecast of it |
| `r` | Run the selected item: a calculation, or all calculations for a company, which also keeps a forecast of it. On **Companies**, keep a forecast of each |
| `/` | Find; `n` goes to the next match |
| `q` | Quit |

**Browse companies** lists well-known technology companies by group, such as Chips or Software.
Choose one and press `a` to follow it, then `u` to fetch its data. `●` marks those you follow. Being
listed says nothing about how a company may do.

`●` ready, `◐` working, `○` no data, `✗` failed. Opening the interface keeps no
forecast. The first one kept each day is final, so press `u` before `r`. What
an agent stores appears within a few seconds.

"Data" in the tree has the last result for each source, and the day when it was last updated.
Importing a file of prices does not count as an update.

The line under the notice says how old the data is, counted from the last successful update of
the source that has waited longest, and how many sources failed last time. It also shows the
worker, which runs the calculations and starts when one first needs it. "Not available" means
that Python or uv is missing, and "failed" that the worker stopped. Run a calculation with `r`
to try again and see the reason.

## Calculations

Press `r` on a company to run all of its calculations, or on one of them to run only that. The
US market has the same calculations. **Notes**, beside them, holds what agents noted, with
sources, and for a company **Opinions of agents** holds what they concluded.

The kinds are returns, volatility, chaos and simulation. They need ten,
five and two years of prices for volatility, chaos and simulation. They describe risk and past behaviour; **no forecast uses them**, because none could be
shown to predict.

## Every day

1. Press `u` for new accounts, prices and research data. This also keeps a forecast of each
   company that was updated.
2. Press `d` on **Companies** to see them side by side.
3. Open **Past forecasts** to compare them with what happened.

The first forecast of each day is kept and can never be changed. The first verdict comes a
year after the first forecast. To have this done for you, ask an agent for a daily refresh.

## With an AI agent

The plugin holds four skills: daily refresh, research a company, analyse a company, and explain
the evidence. It starts `market mcp`, whose tools fetch and import data, run calculations, and
keep notes with their source. Everything lands in the same database. Agents
use these tools alone: there are no commands for them to run.

**Research a company** combines the models with the agent's own analysis. The agent fetches
what is missing, such as prices, and stores it. It runs the calculations and the forecast,
reads filings and news, and keeps a written opinion: bearish, neutral or bullish, with reasons.
The opinion stands beside the forecast and never changes it, because no test shows that agents
can predict returns. Like forecasts, opinions are never changed or deleted.

Many sources of prices need an account. The agent asks you if it finds none that works without.

You start the agent yourself. While the interface is open, what the agent stores appears there
within a few seconds. Agents use your own account with their maker, which may cost money.

### Set up an agent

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
- Downloads from Nasdaq were tested only against a local copy: it drops connections from the
  cloud machines used for development. Forecasts were tried on real prices from a file.
- Shiller's file ended in September 2023 when last checked, so what depends on it is old.

## Settings

| Variable | Meaning |
|---|---|
| `MARKETPRED_DB` | Where the database is. Otherwise in your configuration directory |
| `MARKETPRED_SEC_CONTACT` | Contact address for the SEC, optional |
| `MARKETPRED_PYTHON` | A Python with the packages, instead of uv |

To remove everything the program stored, delete the database file and the directories beside it
that start with `worker-`, `plugin-` and `bin-`.
