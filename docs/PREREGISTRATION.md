# Pre-registration

Written on 2026-12-22, before any backtest code existed in this repository and before any
result was computed. Nothing above [Amendments](#amendments) changes after results are
seen.

**What this cannot fix.** The author is a language model that has read the finance
literature, and knows in outline which effects were published and how markets behaved after
2007. The hypotheses are not independent of the data. The holdout guards against tuning in
this project, not against decades of earlier research on the same series.

## Outcomes and baselines

A forecast is made at the end of month t. The outcome is an average annual log return over
H = 1, 3 or 5 years.

| Study | Outcome | Baseline to beat | Data |
|---|---|---|---|
| Market | Real total return of US stocks | Mean of the training outcomes | Shiller, 1871 to 2023-09 |
| Cross-section | Each of ten US decile portfolios minus the US market | Zero: the market return | Ken French deciles, value-weighted |
| Crowding | Each of four US factors: HML, RMW, CMA, WML | That factor's mean training outcome | Ken French factors |
| Risk | Log of the standard deviation of monthly US market returns over the next H years | `a + b·v`, least squares, no shrinkage, where v is the log standard deviation of the past 36 months | Ken French market, from 1926-07 |

Timing:

- Ken French outcomes run from month t+1.
- Shiller prices are monthly averages, so one month is skipped: his outcomes run from the
  average of month t+1. CPI is treated as public one month after the month it describes and
  earnings and dividends six months after. CAPE at t uses only what was then public.
- A training outcome is used only once every figure in it is public.

## Models

"Shrink" multiplies the estimated effect by a tuned factor s from {1, 0.75, 0.5, 0.25}. A
model with a claimed direction has its effect set to zero when the estimate has the wrong
sign.

| ID | Model | Definition | Claim |
|---|---|---|---|
| M1 | `cape` | `mean + s·b·(x − mean x)`, x = log CAPE | b < 0 |
| M2 | `regime` | Two states: past 12-month volatility above or below its training median. Forecast is the overall mean plus s times the state's deviation from it | States differ |
| M3 | `neighbours` | Chaos theory. Embed past annual returns (this year, last year, …) in m dimensions; average the outcomes of the k nearest examples. k from {5, 10, 20, 40}, m from {2, 3, 4} | Near states have like futures |
| M4 | `equal-weight` | Mean of M1, M2, M3 and the baseline | Averaging helps |
| M5 | `hedge` | Game theory. Multiplicative weights over the same four: weight ∝ exp(−η·L), L the sum of known squared errors divided by the largest seen, η = √(8·ln 4 / n), n the number of known errors | Adapting helps |
| M6 | `minimax-regret` | Game theory. Weights over the same four, on a grid of step 0.25, that minimise the largest regret over past ten-year blocks. Regret is the mix's mean squared error minus that of the best single model in the block | Robust weights help |
| X1 | `value` | `s·b·z`, pooled least squares through the origin over all ten deciles, z evenly spaced from −1 to +1 by decile; +1 is high book-to-market | b > 0 |
| X2 | `profitability` | Same; +1 is high operating profitability | b > 0 |
| X3 | `investment` | Same; +1 is low asset growth | b > 0 |
| X4 | `momentum` | Same; +1 is high 12-2 month return | b > 0 |
| X5 | `low-volatility` | Same; +1 is low variance | b > 0 |
| X6 | `low-beta` | Same; +1 is low beta | b > 0 |
| C1 | `crowding` | Game theory. Replicator dynamics from equal shares over 60 months gives share ∝ exp(sum of log returns). Forecast is the factor's mean plus `s·b·(share − ¼)`, pooled | b < 0 |
| R1 | `entropy` | Chaos theory. Baseline plus `s·c·(e − mean e)`, fitted to the baseline's residuals; e is normalised permutation entropy, order 4, delay 1, of the past 120 monthly returns | Error falls |
| R2 | `hurst` | Chaos theory. Same with the DFA-1 exponent of absolute returns over the past 120 months, boxes 8, 10, 12, 15, 20, 24, 30 | Error falls |

**D1, nonlinear structure.** Reported separately, with no grade and no weight. Series: log
monthly US market returns from 1927-07 to 2006-12, each divided by the standard deviation
of the 12 months before it. Statistic: mean squared one-step error of a 10-nearest-neighbour
forecast in 3 dimensions, delay 1, leaving out neighbours within 12 months. It is compared
with 199 IAAFT surrogates. A rank p < 0.05 is reported as "nonlinear or non-stationary
structure", which a purely random process with changing volatility can also produce. It is
not called chaos. The largest Lyapunov exponent is reported beside its surrogate range.

Residual income, price-to-earnings fair value and consensus earnings have no
survivorship-free data here. They are **untested**, not supported.

## Procedure

- **Walk forward, monthly.** At month t a model trains only on examples whose outcome was
  public by t. This is the purge.
- **First forecast:** the first month with at least 120 training months.
- **Tuning** happens inside each fit. The last third of the training months scores each
  setting after fitting on earlier months, purged the same way. If fewer than 60 months
  remain to fit on, or no setting scores better, the setting is s = 0.5, or k = 20 and
  m = 3.
- **Combinations** M5 and M6 use only errors public by t. Until 120 are known they use equal
  weights.
- **Development window:** outcomes that ended by 2006-12.
- **Holdout:** forecasts made from 2007-01. Run once, after development results are
  committed.

## Metrics

- **Errors.** Squared errors of the model and of the baseline are each averaged over the
  portfolios of a month, so a month counts once.
- **Out-of-sample R²** = 1 − (sum of the model's errors / sum of the baseline's).
- **p-value.** d = baseline error − model error, so d > 0 favours the model. The null is
  mean(d) ≤ 0. From 4,999 circular block bootstrap resamples with blocks of 12·H months,
  p = (1 + number of resamples with mean(d*) − mean(d) ≥ mean(d)) / 5,000.
- **Holm correction** in development across all models and horizons of the same study.
- **80% intervals.** Forecast ± the model's root-mean-square training error × 1.2816 × f. The factor f is the
  one that makes development coverage 80%. Coverage is judged on the holdout.
- **Brier score** of the probability that the outcome beats the baseline forecast, against
  always forecasting the development frequency. Reported, not graded.
- **Economic test (X1 to X6).** The three deciles nearest z = +1, fixed in advance, equally
  weighted, minus the market, monthly over the holdout, less assumed yearly costs: 0.6%
  (value, low volatility, low beta), 0.4% (profitability), 1.2% (investment), 3.0%
  (momentum). The deflated Sharpe ratio counts six trials.
- **Replication (X1 to X4).** HML, RMW, CMA and WML in Europe, Japan, Asia-Pacific excluding
  Japan and emerging markets, equally weighted over the regions available each month, from
  their first month. Mean monthly return above zero, one-sided, Newey-West with 12 lags.
  This tests that the long-short premium exists elsewhere. It is not specific to a horizon
  and does not show that the long side alone beats a foreign market.
- **Probability of backtest overfitting** over the settings of each tuned model, in
  development, by combinatorially symmetric cross-validation with 10 blocks. Reported.

## Grades, per model and horizon

| Grade | Rule | Weight |
|---|---|---|
| **A** strong | B, and replication p < 0.05, and deflated Sharpe ≥ 0.90 | 1 |
| **B** moderate | C, and holdout p < 0.10, and holdout interval coverage from 65% to 95% | 0.75 |
| **C** weak | Development R² > 0 with Holm p < 0.05, and holdout R² > 0 | 0.25 |
| **D** not supported | Anything else | 0 |
| **Untested** | No suitable data | 0 |

Caps:

- A holdout shorter than five blocks of 12·H months cannot support the bootstrap. The grade
  is then at most C. This applies to every five-year test, and to three-year market tests.
- M, C1 and R models have no replication or Sharpe test, and X5 and X6 have no regional
  factor. They reach B at most.

**Use in a forecast.** For one outcome and horizon:
`baseline + Σ wᵢ·(forecastᵢ − baseline) / max(1, Σ wᵢ)`. With no supported model this is the
baseline. X1 to X6 are combined for a company. C1, R1 and R2 are reported and do not enter
a company forecast.

## Clarifications

Made while writing the code and before any result was computed.

- 2026-12-22: ties between settings go to s = 0.5, or k = 20 and m = 3.
- 2026-12-22: M6 has only complete ten-year blocks; the last one also takes the months
  since it ended.
- 2026-12-22: M2 and M3 use price returns before inflation and dividends, because Shiller's
  dividends are public only after six months.

- 2026-12-22: the economic test starts in 2007-02, the first month a holdout forecast covers.

### From portfolios to one company

Written on 2026-12-22, after the development results and before the holdout was run. It
changes no test and no grade.

The deciles are re-sorted: momentum every month, the others every June. A result over five
years is about a portfolio that keeps replacing its members. A company that is held drifts
out of its decile, so the result does not carry over in full. When a premium is applied to
one company, the yearly effect is therefore multiplied by:

| Premium | 1 year | 3 years | 5 years | Assumption |
|---|---|---|---|---|
| Momentum | 1/2 | 1/6 | 1/10 | Half the effect in the first year, none after |
| Value, profitability, investment | 1 | 0.77 | 0.61 | Full in the first year; each later year keeps 3/4 of the one before |

These factors are judgements, not estimates. No test here measures how long one company
keeps a premium. The program must say so where it shows a company forecast.

## Amendments

An amended or added model is graded at most C until five blocks of data dated after
the amendment exist, because the holdout has been seen. Its p-value is corrected over the
enlarged study. Grades already issued stay as they were.

### 2026-12-23: volatility model R3

Written before its code and before any result. It joins the risk study, so its p-values are
corrected over the nine tests of R1, R2 and R3. The three tests in the published report keep
their figures.

| ID | Model | Definition | Claim |
|---|---|---|---|
| R3 | `garch` | Baseline plus `s·c·(g − mean g)`, fitted to the baseline's residuals, as for R1 and R2 | c > 0; error falls |

- **g** is the log of the standard deviation that a volatility model expects for the monthly
  returns over the next H years: the square root of the average of its 12·H expected monthly
  variances.
- **The volatility model** is that of Glosten, Jagannathan and Runkle (1993) with one lag of
  each term, a constant mean and Student-t errors. It is fitted by maximum likelihood to all
  monthly US market returns known at t, at least 120. The mean is estimated with the rest.
- **Failures.** If the fit does not converge, or its persistence is 1 or more, g is the log
  standard deviation of all returns known at t. The number of such months is reported.
  Clarified on 2026-12-23, while writing the code and before any result: "1 or more" means
  above 0.999999, because the search stops at 1 give or take rounding.
- **Everything else** is as registered: data, baseline, windows, tuning, metrics and grades.
- **Holdout.** Run once, and only for horizons that pass development. The holdout period has
  been seen by its author, so the grade is at most C.

**Simulation of prices.** The program can also simulate paths of a company's price from its own
past. That is a picture of assumptions and not a tested forecast. It is always marked as
untested, is not kept as a forecast, and never changes one.

### 2026-12-29: one month and one quarter

Written before its code and before any result at these horizons. The program stops forecasting
one, three and five years ahead, because its user finds that no use. H is now **1 or 3 months**.
One week is left out: the figures behind the return studies are monthly. The results at one to
five years stay in [EVIDENCE.md](EVIDENCE.md) as published.

**What is already known.** The author has seen the results at long horizons, holdout included,
and knows from the literature that volatility persists over months, and that momentum was strong
before 2007 and weak after. The daily returns below have not been used in this project before.
Only their first rows were looked at, to learn the layout of the files.

**Returns, tested again: M1 to M6, X1 to X6 and C1.** As registered, except:

- The market outcome is the total return of US stocks **before inflation**, from Ken French's
  month-end returns, from 1926-07. Shiller's monthly average prices understate movements over
  one month. His figures still give the features of M1 to M3, with the same delays. No month is
  skipped, because the outcome starts after the month whose average is the last price used.
- **Economic test.** It has no horizon, and its results are known: only profitability earned
  more than the market after assumed costs. A premium with a loss there is graded D whatever its
  R² is. This decides against the other five in advance, and their R² is reported all the same.
- One company is assumed to keep the whole of a premium for up to a quarter. This is a
  judgement, as before.

**Not tested again:** R1 to R3. Their outcome, the standard deviation of monthly returns, does
not exist for one month and says little for three. The study below takes their place.

**Volatility, a new study.** Its question is whether recent movements tell how much a price will
move next, better than the plain average over five years that the program uses today.

- **Data.** Daily value-weighted returns of Ken French's 49 industry portfolios, and of the US
  market, from 1926-07. They stand in for single companies, for which there is no data without
  survivorship. A month's variance is the mean squared daily log return. A month with fewer than
  15 days of data for a portfolio is missing.
- **Notation.** A(n) is the average of the last n months' variances. E is their weighted average
  over 60 months, in which each month counts 0.53 times the one after it. This is close to the
  factor of 0.97 a day that RiskMetrics uses for monthly forecasts.
- **Outcome.** ½·log(average variance of the next H months / A(60)), so that figures of any
  portfolio or company are comparable. A case needs 60 months, all above zero.
- **Fitting.** Least squares with a constant, over all portfolios together, without shrinkage
  or tuning.

| ID | Model | Features | Claim |
|---|---|---|---|
| Baseline | `five-year-average` | None: a constant times A(60) | |
| V1 | `ewma` | ½·log(E / A(60)) | Error falls |
| V2 | `three-windows` | ½·log(A(1)/A(60)), ½·log(A(3)/A(60)), ½·log(A(12)/A(60)); the idea of Corsi's HAR model (2009) | Error falls |

**Procedure and grades.** As registered, except:

- Bootstrap blocks are 12 months at both horizons, because calm and wild periods last longer
  than H.
- Holm's correction covers all tests of a study at the two new horizons.
- **Holdout.** Forecasts from 2007-01. It is run once, and only for tests that pass
  development. The grade is at most C, until 60 months of data dated after today exist. This is
  stricter than the five blocks asked for above, which would be over in a few months.

**Use in a forecast.** A premium graded C has the registered weight. The volatility model sets
only how wide the range is. If one is graded C at a horizon, it replaces the average there in
full. If both are, the one with the higher R² in development is used. A company's own past
variances are put into the fitted model, with months of 21 trading days that end on the day of
the forecast, and as many of the 60 as it has, at least 24.

**Reported, not graded.** For the same portfolios in the holdout: how often the 80% range of
the return over H months held the outcome, and the mean interval score of Gneiting and Raftery
(2007), which rewards ranges that are both narrow and right. Ranges are normal around the
market's past mean return. Those of the baseline and of each model that passed are compared.
