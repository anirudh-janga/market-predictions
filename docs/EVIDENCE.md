# What the evidence shows

**Nothing here predicts which way a price goes. Recent movements do predict how much it moves.**
Fifteen models were tested at one month and at one quarter on 2026-12-29:

- all 26 tests of thirteen models of **returns** end in grade D, "not supported";
- all 4 tests of two models of **volatility** pass, and beat the plain average of the past five
  years on data that they had not seen. They get grade C, the highest that new models can have
  until there are five more years of data.

Until that day the program forecast one to five years ahead; those [48 tests](#one-to-five-years)
all failed. [Options prices](#options-prices) were tested as well, and failed.

The rules were written down before any result was seen, in
[PREREGISTRATION.md](PREREGISTRATION.md). Development used outcomes that ended by 2006. The held-back
data since 2007 is only for models that pass development, and is used once.

## Volatility

The question was how much the US market and 49 industries would move over the next month or
quarter. R² is the share of the plain average's squared error that the model removed.

| Model | Months | R² to 2006 | Corrected p | R² since 2007 | p | In range | Grade |
|---|---|---|---|---|---|---|---|
| ewma | 1 | 38.7% | 0.0008 | 47.0% | 0.004 | 77% | C |
| three-windows | 1 | 39.5% | 0.0008 | 47.6% | 0.004 | 76% | C |
| ewma | 3 | 40.1% | 0.0008 | 41.7% | 0.011 | 74% | C |
| three-windows | 3 | 40.9% | 0.0008 | 41.4% | 0.012 | 73% | C |

What this means for a range of returns, since 2007. The score rewards ranges that are both narrow
and right, in percent of the price; lower is better.

| Range from | Months | 80% range held | Score |
|---|---|---|---|
| five-year-average | 1 | 78% | 24.8 |
| ewma | 1 | 79% | 23.4 |
| three-windows | 1 | 79% | 23.3 |
| five-year-average | 3 | 82% | 43.4 |
| ewma | 3 | 83% | 41.2 |
| three-windows | 3 | 83% | 41.2 |

So ranges got 5% to 6% better, not 40%: even a range of the right width cannot say where in it the
price will end. `three-windows` did better in development at both horizons, so the program
uses it for the range of a company.

The tests were of industries. A single company moves more, and jumps on its own news. How well the
model does there is not known, and past forecasts will show it. A look at one company, IBM since
2005, was mixed: its ranges scored 2% better than the average at a month and 2% worse at a
quarter. One company is too little to conclude anything from.

### A blend with Chronos-3

Chronos-3 is a neural network that Amazon trained on many kinds of time series. It was asked in
every month since 1931 how much the market and each industry would move next, and its answer was
averaged with that of `three-windows`. The registered rule chose its weight from past errors, and it
settled at 40%, the most that it was allowed. R² is here the share of the squared error **of
`three-windows`** that the blend removed, so these figures are a small gain on top of the large one
above.

| Months | R² to 2006 | Corrected p | R² since 2007 | p | R² since 2025-02 | Chronos-3 alone since 2007 | Grade |
|---|---|---|---|---|---|---|---|
| 1 | 1.7% | 0.0008 | 2.1% | 0.004 | 3.5% (20 months) | -0.5% | C |
| 3 | 2.5% | 0.0154 | 4.3% | 0.013 | 5.8% (18 months) | 4.4% | C |

The blend passes all three conditions, so the program will use it for the range of a company.

- **The gain is small**, and ranges will look much the same. At one month Chronos-3 alone is no
  better than the simple formula. The two make different mistakes, and averaging removes some.
- **Results before 2025-02 may flatter it.** Chronos-3 was trained on data up to 2025-01-15. Its list
  of sources names no share prices, but it may know something of those years.
- **The clean months are few.** They point the same way, and they are too few to prove anything.
- As before, the tests were of industries, not of single companies.

## Options prices

The price of an option shows how much its buyers and sellers expect a share to move. The question was
whether adding that to `three-windows` makes its forecast for a quarter better. The test was
registered on 2026-12-29 and run once. **It failed, so options prices have no weight in the
prediction (grade D).**

The test used the VIX, which is what options on the 500 largest US companies expect, for forecasts made
from 1993-03 to 2006-09. That is 163 months. R² is the share of the squared error of `three-windows`
that was removed.

| Forecast | R² | p |
|---|---|---|
| `three-windows` mixed with options, at the weight that did best so far | +8.5% | 0.19 |
| Options alone, corrected for expecting too much | -2.0% | not a test |
| Options alone, as they are | -111% | not a test |

- **The mix did better, but it may be luck.** With no true advantage, a result this good comes up in
  about one of five such tests. The limit was one in twenty.
- **Options expected far too much movement.** Taken as they are, they are much worse than looking at
  how much prices moved lately.
- **What is not known.** The data since 2007 and the check on Apple were not looked at, because the
  rules keep them for ideas that pass. The options behind the VIX end in 30 days, not in a quarter, and
  no free source has a long history for many single companies. So this does not show that
  options are useless, only that there is no good evidence here that they help.

The figures as saved are in [evidence/options-2026-12-29.json](evidence/options-2026-12-29.json).
The code of the test is not in the program. The last commit that had it is
[`3e8e890`](https://github.com/anirudh-janga/market-predictions/tree/3e8e89067bd03764faf81263542b1b1271048f97), where
`go run ./cmd/study refresh` and then `go run ./cmd/study -results <new file> options` repeat it.

## Returns

None of these passed development, so the held-back data was not used on them.

- **Momentum** came closest, and removed 3.8% of the squared error at a quarter. Alone, that would be
  unlikely to be luck. Among twelve tests of its study it is not enough (corrected p = 0.079). It
  also lost to the market after costs since 2007.
- **Value** and **investment** pointed the expected way, too weakly.
- **Market timing** by valuation, by calm and wild periods, or by similar past moments did not beat
  the plain average. Neither did any mix of them.
- **Entropy, long memory and GARCH**, the risk models tested before, were not tested again. Their
  outcome does not exist for one month.

The corrected p-value allows for the number of tests in a study; below 0.05 passes.

| Model | Months | Development R² | p | Corrected p | Grade |
|---|---|---|---|---|---|
| cape | 1 | +0.8% | 0.144 | 1.000 | D |
| regime | 1 | -0.7% | 0.870 | 1.000 | D |
| neighbours | 1 | -4.0% | 0.986 | 1.000 | D |
| equal-weight | 1 | +0.1% | 0.426 | 1.000 | D |
| hedge | 1 | +0.1% | 0.411 | 1.000 | D |
| minimax-regret | 1 | +0.0% | 0.482 | 1.000 | D |
| cape | 3 | +3.3% | 0.079 | 0.953 | D |
| regime | 3 | -2.2% | 0.881 | 1.000 | D |
| neighbours | 3 | -11.7% | 0.993 | 1.000 | D |
| equal-weight | 3 | +0.1% | 0.483 | 1.000 | D |
| hedge | 3 | +0.2% | 0.420 | 1.000 | D |
| minimax-regret | 3 | -0.4% | 0.595 | 1.000 | D |
| value | 1 | +0.3% | 0.021 | 0.212 | D |
| value | 3 | +0.8% | 0.023 | 0.212 | D |
| profitability | 1 | +0.1% | 0.275 | 1.000 | D |
| profitability | 3 | +0.4% | 0.253 | 1.000 | D |
| investment | 1 | +0.4% | 0.078 | 0.626 | D |
| investment | 3 | +1.0% | 0.082 | 0.626 | D |
| momentum | 1 | +1.3% | 0.009 | 0.095 | D |
| momentum | 3 | +3.8% | 0.007 | 0.079 | D |
| low-volatility | 1 | -0.0% | 0.555 | 1.000 | D |
| low-volatility | 3 | -0.1% | 0.545 | 1.000 | D |
| low-beta | 1 | -0.1% | 0.910 | 1.000 | D |
| low-beta | 3 | -0.2% | 0.899 | 1.000 | D |
| crowding | 1 | +0.0% | 0.462 | 0.702 | D |
| crowding | 3 | +0.2% | 0.351 | 0.702 | D |

The middle of a forecast for a company is therefore the average past return of the market. The program still shows what each model says, with its grade beside it.

## One to five years

Sixteen models were tested at one, three and five years. All 48 tests end in grade D. The
held-back data is every forecast made from 2007 on whose outcome is known. It was run once, on
2026-12-22. A volatility model was registered and tested a day later. The data ends in 2026-10,
except for the six market models: Shiller's file ends in 2023-09. The figures as saved are in
[evidence](evidence/).

### What happened

- **Momentum** was the only model to pass development, at all three horizons. After 2006 it
  had no edge, and lost 3.0% a year to the market after assumed costs.
- **Value** and **investment** looked good before 2007 and pointed the wrong way after.
- **Profitability** did the opposite. It failed development and then did well after 2006.
  Picking it now would be choosing the winner after the race. It is the idea most worth
  testing on data that does not exist yet.
- **Chaos theory.** Forecasting from similar past moments did worse than a plain average.
  Market returns show no nonlinear structure beyond what linear imitations have
  (p = 0.165). Entropy and long memory failed to improve forecasts of risk in development.
  Entropy did better in the holdout at three and five years, which the rules do not let us
  count either.
- **Changing volatility.** The usual model of volatility that rises after falls and then
  settles (GJR-GARCH) did not improve on a forecast from the past three years' volatility. It
  failed development at every horizon, so its holdout was not run. It fitted in every month.
- **Game theory.** Hedge and minimax regret combined four market models, and could not find
  skill that the four did not have. Crowding pointed the expected way in the holdout but was
  too weak to tell from luck.

### All results

R² is how much of the baseline's squared error the model removed, so above zero is better
than the baseline. Development p-values are corrected for the number of tests in a study.
"Outcomes" is how many that do not overlap fit in the holdout. "In range" is how often the 80%
range held the outcome.

| Model | Years | Development R² | Corrected p | Holdout R² | p | Outcomes | In range | Grade |
|---|---|---|---|---|---|---|---|---|
| cape | 1 | -0.9% | 1.000 | -0.6% | 0.545 | 15 | 89% | D |
| regime | 1 | -1.0% | 1.000 | +1.3% | 0.133 | 15 | 89% | D |
| neighbours | 1 | -13.5% | 1.000 | -1.7% | 0.583 | 15 | 90% | D |
| equal-weight | 1 | -0.4% | 1.000 | +1.1% | 0.294 | 15 | 88% | D |
| hedge | 1 | -0.3% | 1.000 | +1.0% | 0.290 | 15 | 88% | D |
| minimax-regret | 1 | -2.7% | 1.000 | +1.0% | 0.122 | 15 | 89% | D |
| cape | 3 | +0.5% | 1.000 | -32.1% | 0.964 | 4 | 100% | D |
| regime | 3 | -0.4% | 1.000 | -2.0% | 0.954 | 4 | 99% | D |
| neighbours | 3 | -14.9% | 1.000 | -66.7% | 0.968 | 4 | 96% | D |
| equal-weight | 3 | +1.2% | 1.000 | -13.5% | 0.945 | 4 | 99% | D |
| hedge | 3 | +1.2% | 1.000 | -11.6% | 0.985 | 4 | 100% | D |
| minimax-regret | 3 | +1.2% | 1.000 | -13.7% | 0.932 | 4 | 100% | D |
| cape | 5 | +3.3% | 1.000 | -58.0% | 1.000 | 2 | 100% | D |
| regime | 5 | +0.6% | 1.000 | +0.6% | 0.207 | 2 | 100% | D |
| neighbours | 5 | -5.0% | 1.000 | -55.4% | 0.935 | 2 | 96% | D |
| equal-weight | 5 | +4.1% | 1.000 | -14.5% | 0.971 | 2 | 100% | D |
| hedge | 5 | +2.5% | 1.000 | -21.3% | 1.000 | 2 | 100% | D |
| minimax-regret | 5 | -0.5% | 1.000 | -13.3% | 0.908 | 2 | 100% | D |
| value | 1 | +2.7% | 0.156 | -3.4% | 0.987 | 18 | 70% | D |
| value | 3 | +7.5% | 0.092 | -12.7% | 0.989 | 5 | 77% | D |
| value | 5 | +13.0% | 0.069 | -27.2% | 1.000 | 2 | 72% | D |
| profitability | 1 | +1.1% | 1.000 | +4.1% | 0.081 | 18 | 74% | D |
| profitability | 3 | +4.2% | 0.711 | +17.8% | 0.007 | 5 | 79% | D |
| profitability | 5 | +7.2% | 0.156 | +31.8% | 0.000 | 2 | 85% | D |
| investment | 1 | +3.3% | 0.678 | -4.9% | 0.963 | 18 | 79% | D |
| investment | 3 | +6.5% | 0.678 | -16.9% | 0.927 | 5 | 88% | D |
| investment | 5 | +8.6% | 0.711 | -37.3% | 0.962 | 2 | 93% | D |
| momentum | 1 | +16.0% | 0.010 | -0.0% | 0.506 | 18 | 70% | D |
| momentum | 3 | +37.9% | 0.004 | -11.5% | 0.805 | 5 | 72% | D |
| momentum | 5 | +53.4% | 0.004 | -15.2% | 0.824 | 2 | 73% | D |
| low-volatility | 1 | -1.3% | 1.000 | -2.1% | 0.789 | 18 | 77% | D |
| low-volatility | 3 | +2.2% | 1.000 | +4.4% | 0.262 | 5 | 89% | D |
| low-volatility | 5 | +6.1% | 0.869 | +13.5% | 0.000 | 2 | 85% | D |
| low-beta | 1 | -0.6% | 1.000 | -1.3% | 0.937 | 18 | 71% | D |
| low-beta | 3 | -3.2% | 1.000 | -2.8% | 0.939 | 5 | 78% | D |
| low-beta | 5 | -8.2% | 1.000 | -7.3% | 0.934 | 2 | 81% | D |
| crowding | 1 | +1.7% | 0.271 | +2.3% | 0.138 | 18 | 89% | D |
| crowding | 3 | +4.4% | 0.271 | +1.0% | 0.169 | 5 | 85% | D |
| crowding | 5 | -1.7% | 0.587 | +0.3% | 0.380 | 2 | 82% | D |
| entropy | 1 | -6.0% | 1.000 | -2.2% | 0.834 | 18 | 83% | D |
| hurst | 1 | -1.3% | 1.000 | -3.4% | 0.971 | 18 | 81% | D |
| entropy | 3 | -36.4% | 1.000 | +4.4% | 0.122 | 5 | 89% | D |
| hurst | 3 | -2.5% | 1.000 | -5.2% | 0.970 | 5 | 81% | D |
| entropy | 5 | -64.6% | 1.000 | +3.6% | 0.019 | 2 | 100% | D |
| hurst | 5 | +5.2% | 1.000 | -15.5% | 0.934 | 2 | 73% | D |
| garch | 1 | -0.2% | 1.000 | not run | | | | D |
| garch | 3 | +1.1% | 1.000 | not run | | | | D |
| garch | 5 | -1.6% | 1.000 | not run | | | | D |

The deciles each idea favours, against the US market from 2007-02, after assumed costs; and the
long-short premium outside the US from 1990:

| Model | Net return beyond the market, a year | Deflated Sharpe | Premium abroad, a year | p |
|---|---|---|---|---|
| value | -0.6% | 0.03 | +6.2% | 0.0002 |
| profitability | +1.3% | 0.51 | +2.7% | 0.0002 |
| investment | -0.8% | 0.01 | +2.4% | 0.0157 |
| momentum | -3.0% | 0.00 | +7.7% | 0.0000 |
| low-volatility | -0.4% | 0.02 | not published | |
| low-beta | -2.3% | 0.00 | not published | |

The premiums abroad are positive and unlikely to be luck. But they are long-short, before
costs. In the US the long side of value, investment and momentum lost to the market.
Profitability earned 1.3% a year more than the market, but its deflated Sharpe of 0.51 is far below
the 0.90 required.

### Limits

- The holdout has 15 to 18 separate one-year outcomes, depending on the study, and only two
  of five years. A real but
  small effect could be missed. "Not supported" does not mean "disproved".
- These ideas were published, and the data chosen, by people who knew much of this history.
  That favours the models, and they still failed.
- The US market is one that survived and did well. Its average return may flatter the future.
- Portfolios include companies that later failed. Fair-value models for single companies
  could not be tested without such data, so they are marked **untested**.
- Company results would be noisier than these portfolio results.

## Run it again

    go run ./cmd/study refresh
    go run ./cmd/study -results /tmp/results.json develop
    go run ./cmd/study -results /tmp/results.json confirm   # repeats what is published; never tune on it

This runs the models whose code is still here: those of volatility. The others
failed and were removed on 2026-12-29. To run them again, check out the last commit that had them:

| Models | Commit |
|---|---|
| entropy, hurst, garch | f11f50a |
| cape, regime, neighbours, equal-weight, hedge, minimax-regret, crowding; the tests of nonlinear structure and of premiums abroad | 080b064 |
| value, profitability, investment, momentum, low-volatility, low-beta; the tests of costs and of overfitting | 187f530 |

They still count towards multiple testing: a new study of the same question must correct for them.

Data: [Kenneth R. French](https://mba.tuck.dartmouth.edu/pages/faculty/ken.french/data_library.html)
and [Robert J. Shiller](http://www.econ.yale.edu/~shiller/data.htm). It is downloaded, not
redistributed here.

The blend has its own steps, after `refresh`. The first asks Chronos-3 about 54,000 past months at each
horizon and takes about a quarter of an hour:

    go run ./cmd/study ask-chronos
    go run ./cmd/study -blend <new file> develop-blend     # the file must hold []
    go run ./cmd/study -blend <new file> confirm-blend
