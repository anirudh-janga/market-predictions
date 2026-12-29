# market-predictions

> **This is an experiment, for fun. It is not financial advice and must not be used
> for financial benefit.** Its forecasts are often wrong, and the evidence behind each
> model, including the models that failed, is shown next to every number.

A terminal app, with an MCP server for AI agents, that asks one question about a listed
company: *is it likely to be worth more over the next three months, and
how much should anyone believe that answer?*

It does not day trade or cover options.

**What we found:** none of the models tested here, including those from chaos theory
and game theory, could be shown to predict which way a price goes. Recent movements do predict how
much it moves over the next month or quarter, clearly better than a plain average. See
[the evidence](docs/EVIDENCE.md).

## Start

    go install github.com/anirudh-janga/market-predictions/cmd/market@latest
    market

This opens a catalog of well-known companies. Press enter on one to add it to **My stocks**. The
app then downloads its data, runs the calculations and makes a prediction. Press enter on the stock
to open it in place: the prediction shows first, and below it are what each model says and the
evidence for it, fair value, risk and what is not known, each to open in turn. While it is open, the app brings every stock
up to date once a day by itself. For a company outside the catalog, press `a` and type its
ticker and SEC number, such as `KO 21344`. Average returns, volatility and simulations are
calculated in Python, which the app sets up on first use with [uv](https://docs.astral.sh/uv/).

Share prices need one step from you: a free account at [Tiingo](https://www.tiingo.com), whose token
you paste in the app after pressing `t`. The [user guide](docs/GUIDE.md#first-forecast) says more.

AI agents can update the data, run calculations and keep notes through a plugin with skills and
an MCP server. The [user guide](docs/GUIDE.md#with-an-ai-agent) says how to set it up in Claude
Code, OpenCode and Antigravity.

[The plan](docs/PLAN.md) lists how it was built, and [AGENTS.md](AGENTS.md) how to change it.

## Keys

You do everything in the interface. There are no other commands to type.

| Key | Does |
|---|---|
| enter | Add the selected company of the catalog and analyse it; open or close a stock or any other item |
| tab, `1` to `5` | Show another tab: my stocks, catalog, past forecasts, evidence or data |
| `a` | Add a company by ticker |
| `r` | Download what is new and analyse the selected stock again |
| `R` | Do so for all stocks |
| `t` | Enter the token for prices |
| `i` | Import a file of prices for the selected stock |
| `x` | Remove the selected stock; its past forecasts are kept |
| `/` | Find |
| `q` | Quit |

## MCP tools

Agents do everything through these tools. The plugin starts their server, `market mcp`, for them:

| Tool | Does |
|---|---|
| `follow_company` | Start following a US-listed company |
| `list_companies` | List the companies followed |
| `refresh_data` | Download new research data, and accounts and prices of every followed company |
| `import_prices` | Store daily closing prices from CSV text |
| `import_prices_file` | Store daily closing prices from a CSV file on this computer |
| `analyse_company` | Forecast a followed company over the next quarter, with one month beside it |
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
