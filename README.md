# market-predictions

> **This is an experiment, for fun. It is not financial advice and must not be used
> for financial benefit.** Its forecasts are often wrong, and the evidence behind each
> model, including the models that failed, is shown next to every number.

A terminal app, with an MCP server for AI agents, that asks one question about a listed
company: *is it likely to be worth more over the next three months, and
how much should anyone believe that answer?*

It does not help with day trading or trading options.

**What we found:** none of the models tested here, including those from chaos theory
and game theory, could be shown to predict which way a price goes. Recent movements do predict how
much it moves over the next month or quarter, clearly better than a plain average. See
[the evidence](docs/EVIDENCE.md), and [how the prediction works](#how-the-prediction-works) in plain words.

## Start

    go install github.com/anirudh-janga/market-predictions/cmd/market@latest
    market

This opens a catalog of well-known companies. Press enter on one to add it to **My stocks**. The
app then downloads its data, runs the calculations and makes a prediction. Press enter on the stock
to open it in place: the chances of a gain and a loss show first, and below them are what each model says and the
evidence for it, fair value, risk and what is not known, each to open in turn. While it is open, the app brings every stock
up to date once a day by itself. For a company outside the catalog, press `a` and type its
ticker and SEC number, such as `KO 21344`. Average returns and simulations are
calculated in Python, which the app sets up on first use with [uv](https://docs.astral.sh/uv/).

Share prices need one step from you: a free account at [Tiingo](https://www.tiingo.com), whose token
you paste in the app after pressing `t`. The [user guide](docs/GUIDE.md#first-forecast) says more.

AI agents can update the data, run calculations and keep notes through a plugin with skills and
an MCP server. The [user guide](docs/GUIDE.md#with-an-ai-agent) says how to set it up in Claude
Code, OpenCode and Antigravity.

[The plan](docs/PLAN.md) lists how it was built, and [AGENTS.md](AGENTS.md) how to change it.

## How the prediction works

You need no knowledge of finance or maths to read this.

### The word on each stock

Each stock shows one word for the next three months: **bullish** (more likely to rise), **bearish**
(more likely to fall) or **neutral**. It is the view of an AI agent that read the company's reports and the
news, which you start by pressing `g`. It says neutral until an agent has looked, and again
once a view is three months old.

**Nothing has tested yet whether these views are any good.** The app checks each one against the price
three months later, under **Past forecasts**. The word does not come from the
calculations below, because none of them could tell which way a price goes, and it does not change them.

### The chances

Open a stock to see them.

Nobody can say what a share will cost in three months. What can be estimated is how far its price
might move, and from that how likely a gain or a loss is, much as a weather forecast gives a
chance of rain. So the prediction is a few chances, such as "59% chance of a gain, 41% of a loss".
The app works them out in three steps.

**1. Where is the middle?** The app starts from what the whole US stock market has typically
returned over three months since 1926, which is about 2.5%. It does not guess whether this company
will do better or worse: we tested thirteen ideas for telling that, and
[all of them failed](docs/EVIDENCE.md#returns).

It then usually takes a little off, and more for a share that jumps around, because losses hurt more
than equal gains help. $100 that falls 50% and then rises 50% ends at $75, not at $100.

**2. How far might the price move?** This is the real forecast. Prices have calm spells and wild
spells, and both tend to last: a share that jumped around last month will probably do so next month.

The app measures how much the share moved from day to day over the last month, three months
and twelve months, and compares each with its average over up to five years. A formula turns the
three results into the movement to expect. We fitted that formula to a century of prices of the US
market and 49 industries, by the method that draws the best line through dots on a chart. A share
that has been jumpy lately gets a wider spread of possible results.

A second opinion comes from [Chronos-3](https://huggingface.co/amazon/chronos-3-small), a free
neural network by Amazon that learned from many kinds of data how numbers tend to go on. It sees
only how much the share moved in each past month. The app takes a weighted average: the formula
starts at 60% and Chronos-3 at 40%. When predictions come due, the one that was closer gains weight,
slowly. Two opinions that make different mistakes are, on average, a little better than one.
Chronos-3 runs on your own computer. Until it is downloaded, the formula counts for everything.

With less than two years of daily prices, the app uses the share's average movement instead.

**3. What are the chances?** The app draws a bell curve around the middle: results near it are
likely, and results far from it are rare. The chance of a gain is the part of the curve above zero,
and the chance of a loss is the rest. The app also shows how much of the curve lies above +10% and
below -10%, which are the chances of a large gain and a large loss.

Here are two invented shares:

| | Gain | Loss | Gain over 10% | Loss over 10% |
|---|---|---|---|---|
| A calm share | 59% | 41% | 23% | 10% |
| A jumpy share | 52% | 48% | 36% | 30% |

The calm share does not have a higher chance of a gain because it is a better company. Its price is
only less likely to swing below zero. The chance of a gain is close to a coin toss for most shares.
The last two columns say more: the jumpy share is three times as likely to lose over 10%.

The app also shows the chance to beat the market. For that it estimates how closely the share
follows the market, called its *beta*, and how much it moves for reasons of its own.

### How far to trust it

- **It does not know which way the price will go.** The middle is an average of the past, not an
  opinion on the company.
- **The width has some evidence behind it.** We replayed every month since 2007 for the market and the
  49 industries, using only what was known at the time. A range drawn to hold 80% of the results held
  83% of them, and such ranges scored about 5% better than ones from a plain five-year average. That
  was the formula alone. Adding Chronos-3 made the error of the expected movement about 4% smaller,
  which is a small gain. The chances come from the same curve, but were not tested on their own.
  [The evidence](docs/EVIDENCE.md#volatility) has the details.
- **For single companies it is not proven.** They move more than whole industries. The app saves
  every prediction and checks it later. **Past forecasts** shows how often each chance came true.
- **It underestimates crashes.** Extreme moves happen more often than a bell curve says.
- **It does not read the news.** It knows of no coming earnings report or lawsuit. What an AI agent
  finds is shown beside the chances and does not change them.

### Read more

| Idea | Where to start | Research |
|---|---|---|
| Calm and wild spells last | [Volatility clustering](https://en.wikipedia.org/wiki/Volatility_clustering) | [Corsi, 2009](https://econpapers.repec.org/RePEc:oup:jfinec:v:7:y:2009:i:2:p:174-196): forecasting movement from several lengths of time, the idea behind step 2 |
| Averaging several forecasts | [Our test of the blend](docs/EVIDENCE.md#a-blend-with-chronos-3) | [Clemen, 1989](https://doi.org/10.1016/0169-2070(89)90012-5): a review of about 200 papers finds that combined forecasts are usually more accurate |
| Direction is hard to predict | [What we tested](docs/EVIDENCE.md#returns) | [Goyal and Welch, 2004](https://ideas.repec.org/p/nbr/nberwo/10483.html): for the market as a whole, well-known signals did not beat the plain average |
| A few big winners lift the average | | [Bessembinder, 2018](https://econpapers.repec.org/RePEc:eee:jfinec:v:129:y:2018:i:3:p:440-457): the best 4% of US companies account for the whole gain of the US market since 1926, and the rest together only matched safe government bills |
| Fitting a formula to data | [Least squares](https://www.mathsisfun.com/data/least-squares-regression.html) | |
| The bell curve | [Normal distribution](https://www.mathsisfun.com/data/standard-normal-distribution.html) | [Fat tails](https://en.wikipedia.org/wiki/Fat-tailed_distribution): why it misses crashes |
| Following the market | [Beta](https://en.wikipedia.org/wiki/Beta_(finance)) | |

The market and industry prices come from [Ken French's data library](https://mba.tuck.dartmouth.edu/pages/faculty/ken.french/data_library.html).
The code is in [outlook.go](internal/company/outlook.go) and
[volatility.go](internal/volatility/volatility.go).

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
| `/` | Show only what contains what you type; esc ends it |
| `n` | Fold or unfold the notice at the top |
| `?` | List all keys |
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
