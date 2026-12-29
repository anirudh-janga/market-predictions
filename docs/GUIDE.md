# User guide

> **An experiment, for fun. It is not financial advice and must not be used for financial
> benefit.**

## Install

You need Go 1.27 or later. Calculations also need Python with some packages. The app gets them on
first use with [uv](https://docs.astral.sh/uv/): your own if it is installed, or else a fixed
version that it downloads from the Python Package Index, checks and keeps beside the database.
This takes about 25 MB for uv and more for Python and its packages. The first forecast also starts
the download of Chronos-3 in the background: about 300 MB for the model and up to 1.2 GB for the
packages that run it. Forecasts made before it is ready do without it. If you prefer your own Python 3.12 or later with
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
2. Move to a company in the catalog and press enter. This adds it to **My stocks**, downloads its
   data and analyses it. You can add more meanwhile; they wait their turn.
3. When it shows `●`, open it in the tab **My stocks** to read the prediction and the analysis.

For a company outside the catalog, press `a` and type its ticker and SEC number, such as
`KO 21344`.

- The **SEC number** (CIK) is on the company's page at
  [sec.gov](https://www.sec.gov/search-filings). You can leave it out if you set
  `MARKETPRED_SEC_CONTACT` to an address where the SEC can reach you. The address is sent to
  the SEC only and never stored.
- **Prices** come from [Tiingo](https://www.tiingo.com), because no service was found that
  documents its prices and needs no account. Sign up there for free, copy the token from
  [your account](https://www.tiingo.com/account/api/token), press `t` in the app and paste it.
  You do this once. The token is checked, kept in a file that only you can read, and sent to
  Tiingo alone. The free plan is for personal use and allows 50 requests an hour; each stock
  takes one a day.
- Instead, you can import your own file with the columns `date` and
  `close`. Prices should be adjusted for splits, but not for dividends.
  A forecast needs at least two years of prices up to now, and one of the fair-value models
  needs five. Select the stock, press `i` and type the file's path.

## The interface

`market` opens it. Tabs separate the views. Press `tab` for the next one, or its number:

1. **My stocks** lists those you added, each with its prediction in short. Press enter on one to
   open it in place: the prediction in full, and below it the models, fair value, risk,
   calculations, findings of agents, data and limits. Open those in the same way. This tab shows first once you have a stock; before that, the catalog does.
2. **Catalog** lists well-known technology companies by group, such as Chips or Software. `●` marks
   those you added. Being listed says nothing about how a company may do.
3. **Past forecasts** compares them with what happened. **How the methods did** scores each method
   and version against the plain average, for the same stocks and days.
4. **Evidence** has the test results of every model, and the calculations about the US market.
5. **Data** has the last result for each source, and the last problem in full.

A number after a tab counts your stocks, or, with `!`, what went wrong under **Data**. The line at the bottom has
the keys for what is selected; `?` lists all of them.

| Key | Does |
|---|---|
| ↑ ↓ | Move; in a text that is longer than the screen, scroll |
| tab, shift+tab, `1` to `5` | Show another tab |
| enter | Add the selected company of the catalog and analyse it; open or close anything marked `▸` |
| esc | End the filter if there is one; otherwise close the item, or go to the one that holds it |
| `a` | Add a company by ticker |
| `r` | Download what is new and analyse the selected stock again |
| `R` | Do so for every stock, one after another, and then calculate for the US market |
| `g` | Have an AI agent research the selected stock, or stop it. See [below](#with-an-ai-agent) |
| `t` | Enter the token with which prices are downloaded |
| `i` | Import a file of prices for the selected stock, and analyse it |
| `x` | Remove the selected stock. Its data, notes and past forecasts are kept, and adding it again brings them back |
| `/` | Show only the items of this tab that contain what you type. Enter keeps the filter, and esc ends it. Each tab has its own |
| `n` | Fold the notice at the top to one line, or unfold it. It is unfolded each time the program starts |
| `?` | List all keys, or only those for what is selected |
| `q` | Quit |

The keys for a stock also work on anything inside it.

`●` ready, `◐` working, `○` no data, `✗` failed. An analysis keeps a forecast if all downloads for
the stock worked. The first one kept each day is final. What an
agent stores appears within about a second, and a line above the keys says what it was.

Every screen changes by itself while work runs: each stock shows its result once it is there, and
**Data** shows what becomes of each source.

The app keeps itself up to date while it is open. When you open it, and when a new day (UTC) begins, it
downloads what is new for each stock, analyses it, and then calculates for the US market. It does
so once a day, and tries again every hour what it could not download. Stocks that an agent follows are
included. What you ask for goes before what is waiting. `r` and `R` do the same at once.

While the app works, bars above the keys show how many downloads, calculations and predictions
have ended, and which run now. Up to four downloads run at once. The bars show the work of the
interface only, not that of an agent.

Importing a file of prices does not count as an update of the data.

The line under the notice says how old the data is, counted from the last successful update of
the source that has waited longest, and how many sources failed last time. It also shows the
worker, which runs the calculations and starts when one first needs it. "Not available" means
that Python or uv is missing and could not be downloaded, and "failed" that the worker stopped.
Press `r` on a stock to try again; **Calculations** inside the stock gives the reason.

## Calculations

Every analysis of a stock runs its calculations, and their results are inside it under
**Calculations**. **From agents** has what agents concluded and noted, with sources. `R` also runs them for the US
market; those are under **Evidence**.

The kinds are returns and simulation, which needs two years of prices. They describe risk and past behaviour; **no forecast uses them**, because none could be
shown to predict.

## Every day

1. Open the app. It updates everything by itself.
2. Compare the stocks in the list, and open one to see why.
3. Open the tab **Past forecasts** to compare them with what happened.

The first forecast of each day is kept and can never be changed. The first verdict comes a
month after the first forecast. To have this done while the
app is closed, ask an agent for a daily refresh.

## With an AI agent

The plugin holds four skills: daily refresh, research a company, analyse a company, and explain
the evidence. It starts `market mcp`, whose tools fetch and import data, run calculations, and
keep notes with their source. Everything lands in the same database. Agents
use these tools alone: there are no commands for them to run.

**Research a company** combines the models with the agent's own analysis. The agent fetches
what is missing, such as prices, and stores it. It runs the calculations and the forecast,
reads filings and news, and keeps a written opinion: bearish, neutral or bullish, with reasons.
The opinion stands beside the forecast and never changes it, because no test shows that agents
can predict returns. **Past forecasts** shows what prices did in the three months after bullish, neutral
and bearish opinions. Like forecasts, opinions are never changed or deleted.

**From the interface**, press `g` on a stock. This needs [Claude Code](https://code.claude.com/docs/en/setup),
installed and signed in, but not the plugin. The agent works in the background for some minutes while
you go on. The stock shows what it is doing, and inside it are the findings and the opinion, or
why there is none. `g` again stops it. It also stops when you quit, and what it stored is kept.

Such an agent can search the web, read web pages and use this program's tools, except those that
import prices. It has no access to your files, a shell or your other connections. Missing
prices are for you to import with `i`.

**In the agent's own window**, set it up as below and ask it to research a stock. What it stores
appears in the interface within a few seconds. There it can also look for missing prices.

Agents use your own account with their maker, which may cost money. A run from the interface ends
after thirty minutes at most.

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
| Claude Code | The plugin passes `claude plugin validate --strict`. Started by `g`, it finds the skill and connects to the server | A whole job |
| OpenCode | It lists the skills and connects to the server | A whole job |
| Antigravity | Nothing: written from its [documentation](https://antigravity.google/docs/build-plugins/) | Everything |

Any other agent that speaks the Model Context Protocol can start `market mcp`.

## Reading a forecast

- **Bullish, neutral or bearish** is the newest view of an agent on the next three months, and is untested.
  It is neutral until an agent has looked, and again once the view is three months old.
- **Direction** is not predicted by any model here: none has shown that it can tell which way a price goes.
- **Outlook** is for three months from now. A prediction for one month is saved with it, and shows
  only under **Past forecasts**, to learn sooner how the methods do.
- **Chances** show when you open a stock. Those of a gain and of a loss add up to 100%. The gain is over the whole quarter, with
  dividends and before inflation. They sit near an even split for most shares, because nothing here
  predicts direction. The chances to gain or lose over 10% differ more between shares: they
  follow how much the share moved lately. That needs two years of daily prices; with fewer, or
  with monthly ones, they follow the average movement.
- **Past forecasts** shows how often each chance came true beside how often it was said to. With only
  a few forecasts judged, large differences are normal.
- **Grades** run from A, strong, to D, not supported. See [the evidence](EVIDENCE.md).
- **Fair value** comes from models that were never tested here.
- **Compare** orders by the chance of a gain. No model can pick companies, so that order only
  shows whose shares have been steadier.

## Limits

- US-listed companies that file under US accounting rules. Companies with several classes of
  shares may lack a share count, and then cannot be fully analysed.
- The research covers US portfolios. The idea was to look at companies worldwide, but free
  accounts and prices of enough quality were found only for the US.
- The tests were of portfolios. That one company keeps the whole effect for a quarter is a judgement.
- After a split, figures per share can be wrong until the next filing.
- Downloads from Tiingo were tested against a local copy, as no account was at hand during
  development. Forecasts were tried on real prices from a file.

## Settings

| Variable | Meaning |
|---|---|
| `MARKETPRED_DB` | Where the database is. Otherwise in your configuration directory |
| `MARKETPRED_SEC_CONTACT` | Contact address for the SEC, optional |
| `MARKETPRED_PYTHON` | A Python with the packages, instead of uv |

To remove everything the program stored, delete the database file, `tiingo-token` and the directories beside it
that start with `worker-`, `uv-`, `models`, `plugin-` and `bin-`.
