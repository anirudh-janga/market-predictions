# market-predictions

> **This is an experiment, for fun. It is not financial advice and must not be used
> for financial benefit.** Its forecasts are often wrong, and the evidence behind each
> model, including the models that failed, is shown next to every number.

A terminal app, command line and MCP server that ask one question about a listed
company: *is it likely to be worth more over the next one, three and five years, and
how much should anyone believe that answer?*

It does not day trade, time the market in the short term, or cover options.

**What we found:** none of the sixteen models tested here, including those from chaos theory
and game theory, could be shown to predict long-term returns or risk. See
[the evidence](docs/EVIDENCE.md).

## Start

    go install github.com/anirudh-janga/market-predictions/cmd/market@latest
    market follow AAPL --cik 320193
    market refresh
    market

The last command opens one screen with everything in a tree. Volatility, chaos measures and
simulations are calculated in Python, which [uv](https://docs.astral.sh/uv/) sets up on first use.

AI agents can update the data, run calculations and keep notes through a plugin with skills and
an MCP server. Inside tmux, press `g` to start Claude Code, OpenCode or Antigravity on a job in
a new window. See the [user guide](docs/GUIDE.md).

[The plan](docs/PLAN.md) lists how it was built, and [AGENTS.md](AGENTS.md) how to change it.

## Commands

| Command | Does |
|---|---|
| `market` | Open the terminal interface. Outside a terminal, such as in a script, show help |
| `market tui` | Open the terminal interface |
| `market follow TICKER [--cik NUMBER]` | Follow a company. `--cik` is its SEC number, and may be left out if `MARKETPRED_SEC_CONTACT` is set |
| `market companies` | List the companies followed |
| `market refresh` | Download new research data, accounts and prices |
| `market import-prices TICKER FILE` | Read daily closing prices from a CSV file with the columns `date` and `close` |
| `market analyse TICKER` | Forecast a followed company. `analyze` works too |
| `market compare [TICKER...]` | Set companies side by side; all that are followed if none is named |
| `market evidence` | Show how every model did in testing, failures included |
| `market review` | Compare past forecasts with what happened |
| `market calculate SUBJECT [KIND...]` | Run `returns`, `volatility`, `chaos` or `simulation`; all if none is named |
| `market notes SUBJECT` | List what agents noted |
| `market opinions TICKER` | List what agents concluded about a company |
| `market mcp` | Serve AI agents over the Model Context Protocol, on standard input and output |
| `market completion SHELL` | Print a completion script for `bash`, `zsh`, `fish` or `powershell` |
| `market help [COMMAND]` | Explain a command; the same as `--help` after it |

`SUBJECT` is a followed company's ticker, or `us-market`. Commands that print results print JSON
with `--json`.

## MCP tools

`market mcp` offers these to AI agents:

| Tool | Does |
|---|---|
| `follow_company` | Start following a US-listed company |
| `refresh_data` | Download new research data, and accounts and prices of every followed company |
| `import_prices` | Store daily closing prices from CSV text |
| `import_prices_file` | Store daily closing prices from a CSV file on this computer |
| `analyse_company` | Forecast a followed company over one, three and five years |
| `compare_companies` | Analyse several followed companies, or all of them, side by side |
| `show_evidence` | Show how every model did when tested on history, failures included |
| `review_forecasts` | Compare past forecasts with what happened since |
| `list_calculations` | List the calculations that can be run, and current results |
| `run_calculations` | Run calculations on a followed company or the US market, and keep the results |
| `add_note` | Keep a finding about a followed company or the US market, with its source |
| `list_notes` | List the notes on a company or the US market, newest first |
| `add_opinion` | Keep the agent's own conclusion about a followed company, beside the forecast |

## Privacy

The app stores market data and its own forecasts in a local SQLite file. It stores no
personal data. The SEC asks automated clients for a contact address; if you choose to
supply one it is read from your environment, sent only to the SEC, and never saved.

## Licence

MIT, see [LICENSE](LICENSE). Datasets are downloaded by you from their publishers and
are not redistributed here.
