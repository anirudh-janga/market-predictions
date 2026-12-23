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

    go install github.com/anirudh-janga/market-predictions/cmd/marketpred@latest
    marketpred follow AAPL --cik 320193
    marketpred refresh
    marketpred

The [user guide](docs/GUIDE.md) covers prices, the daily routine and the limits. For AI agents
there is a plugin with skills and an MCP server:

    /plugin install marketpred --marketplace anirudh-janga/market-predictions

[The plan](docs/PLAN.md) lists how it was built, and [AGENTS.md](AGENTS.md) how to change it.

## Privacy

The app stores market data and its own forecasts in a local SQLite file. It stores no
personal data. The SEC asks automated clients for a contact address; if you choose to
supply one it is read from your environment, sent only to the SEC, and never saved.

## Licence

MIT, see [LICENSE](LICENSE). Datasets are downloaded by you from their publishers and
are not redistributed here.
