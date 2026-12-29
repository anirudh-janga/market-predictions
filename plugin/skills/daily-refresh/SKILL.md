---
name: daily-refresh
description: Bring the marketpred data up to date and report what changed for the followed companies. Use when the user asks for a daily update, to refresh or fetch market data, or how past forecasts are doing.
---

# Daily refresh

1. Call `refresh_data` once. It is safe to repeat, but the data changes at most daily.
2. Read each source's `error`. Report failures by name; the others are still good.
   - If prices failed, ask the user for a CSV file of closing prices: columns `date` and
     `close`, adjusted for splits but not dividends. A first file needs at least two years up
     to now, better five or more. Pass its path to `import_prices_file`. `import_prices` is for
     a few new rows. Never estimate or invent a price.
3. Call `compare_companies` without tickers. This also keeps the day's forecasts for review.
   Each entry of `failed` has a `ticker` and the `reason` why it has no forecast.
4. Call `run_calculations` for `us-market` and for each company. This takes a few seconds each.
   If Python is missing, say so and go on.
5. Call `review_forecasts`. It lists the forecasts that are due and only counts the others.

## Report

Start with: "An experiment, for fun. Not financial advice."

Then, in a few lines:
- what was updated and what failed, with each company in `failed` and its reason;
- forecasts judged since last time, with the chance of a gain that was given and what happened, and any due without a price;
- `scores`, if there are any: whether the `chances` came true about as often as said, and whether each
  method beat the plain average. A lower range score is better, and a few
  dozen forecasts of neighbouring days prove nothing;
- `agent_opinions`, once some are judged: whether prices did better after bullish than after bearish ones;
- each company's chances of a gain and of a loss for the quarter. Do not call a change from yesterday meaningful: most
  daily changes are noise.

If `ordered_by` says no model has shown skill, say that the order is not a ranking of
prospects.
