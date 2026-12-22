# Pre-registration

Written on 2026-12-22, before any backtest code existed in this repository and before any
result was computed. Hypotheses, data splits, metrics and thresholds below do not change
after results are seen. Later ideas go under [Amendments](#amendments) with a date, and
count towards multiple testing.

**What this cannot fix.** The author is a language model that has read the finance
literature, and knows in outline which effects were published and how markets behaved after
2007. The hypotheses are therefore not independent of the data. The holdout guards against
tuning in this project, not against decades of prior research on the same series.

## What is forecast

The outcome is always an average annual log return over the following H = 1, 3 or 5 years,
starting the month after the forecast is made.

| Study | Outcome | Baseline to beat | Data |
|---|---|---|---|
| Market | Real total return of US stocks | Mean of past outcomes | Shiller, 1871 to 2023-09 |
| Cross-section | Return of a US decile portfolio minus the US market | Zero: the market return | Ken French deciles, value-weighted |
| Crowding | Return of a US factor (HML, RMW, CMA, WML) | That factor's mean past outcome | Ken French factors |
| Risk | Log volatility of monthly US market returns over the next H years | Regression on log volatility of the past 36 months | Ken French market, from 1926-07 |

## Hypotheses

| ID | Model | Claim |
|---|---|---|
| M1 | `cape` | A regression on log CAPE beats the past mean |
| M2 | `regime` | Expected return differs by volatility regime (past 12-month volatility above or below its training median) |
| M3 | `neighbours` | Chaos theory: nearest neighbours in delay-embedded annual returns forecast better than the mean |
| M4 | `equal-weight` | The average of M1 to M3 and the baseline beats the baseline |
| M5 | `hedge` | Game theory: multiplicative weights over the same four beat the baseline |
| M6 | `minimax-regret` | Game theory: the weights that minimise the largest past regret beat the baseline |
| X1 | `value` | High book-to-market deciles beat the market |
| X2 | `profitability` | High operating-profitability deciles beat the market |
| X3 | `investment` | Low asset-growth deciles beat the market |
| X4 | `momentum` | High 12-2 month momentum deciles beat the market |
| X5 | `low-volatility` | Low-variance deciles beat the market |
| X6 | `low-beta` | Low-beta deciles beat the market |
| C1 | `crowding` | Game theory: replicator dynamics. A factor whose share of capital has grown, by the replicator equation on trailing 60-month returns, earns less afterwards |
| R1 | `entropy` | Chaos theory: permutation entropy of the past 120 months improves the volatility forecast |
| R2 | `hurst` | Chaos theory: the DFA exponent of absolute returns over the past 120 months improves it |

Each is tested at three horizons.

**D1, deterministic chaos.** Separately: monthly market returns, divided by trailing
volatility, are more predictable by nearest neighbours one step ahead than 199 IAAFT
surrogates with the same spectrum and distribution (rank p < 0.05). The largest Lyapunov
exponent is reported beside its surrogate range, and is not by itself evidence of chaos.

Residual income, price-to-earnings fair value and consensus earnings have no
survivorship-free data here. They are **untested**, not supported.

## Procedure

- **Walk forward, monthly.** A forecast at month t trains only on examples whose outcome
  window ended at or before t. This is the purge. The outcome starts at t+1.
- **Publication lag.** Shiller earnings are used six months after the month they describe.
- **First forecast** after 30 years of data (market, risk) or 15 (cross-section, crowding).
- **Tuning** happens inside each fit: the last third of the training examples, purged,
  scores the candidate settings. Nothing outside the training set is used.
  Regressions shrink the slope towards zero by a factor from {1, 0.75, 0.5, 0.25}.
  Neighbours choose k from {5, 10, 20, 40} and embedding dimension from {2, 3, 4}.
- **Development window:** forecasts whose outcome ended by 2006-12.
- **Holdout:** forecasts made from 2007-01. Run once, after the development results are
  committed.
- **Global replication (X1 to X4):** HML, RMW, CMA and WML in Europe, Japan,
  Asia-Pacific excluding Japan and emerging markets, equally weighted, from their first
  month. There is no regional low-volatility or low-beta factor, so X5 and X6 cannot
  replicate.

## Metrics

- Out-of-sample R² against the baseline: 1 − (squared error of model / of baseline).
  Portfolios in the same month are averaged first, so a month counts once.
- p-value: one-sided, that the mean squared-error difference is above zero, from a
  circular block bootstrap with blocks of 12·H months and 4,999 resamples.
- Holm correction in development across all models and horizons in the same study.
- 80% intervals: the fitted spread times one factor per model and horizon, chosen on
  development data so that 80% of outcomes fall inside. Coverage is judged on the holdout.
- Brier score for "beats the baseline outcome", against the development base rate.
- Economic test for X1 to X6: the best three deciles, equally weighted, minus the market,
  after assumed yearly costs of 0.6% (value, low volatility, low beta), 0.4%
  (profitability), 1.2% (investment) and 3.0% (momentum). Deflated Sharpe ratio across the
  six strategies.
- Probability of backtest overfitting across every candidate setting of each tuned model.

## Grades, per model and horizon

| Grade | Rule | Weight in a forecast |
|---|---|---|
| **A** strong | B, and replication mean above zero with one-sided HAC p < 0.05, and deflated Sharpe ≥ 0.90 | 1 |
| **B** moderate | Development R² > 0 with Holm p < 0.05; holdout R² > 0 with p < 0.10; holdout coverage of the 80% interval from 65% to 95% | 0.75 |
| **C** weak | Development R² > 0 with unadjusted p < 0.10, and holdout R² > 0 | 0.25 |
| **D** not supported | Anything else | 0 |
| **Untested** | No suitable data | 0 |

A holdout of about 20 years holds only four separate five-year outcomes. A pass there is
weak support and a failure is weak evidence against. The report must say so.

## Amendments

None.
