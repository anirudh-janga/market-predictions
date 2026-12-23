---
name: daily-refresh
description: Bring the marketpred data up to date and report what changed for the followed companies. Use when the user asks for a daily update, to refresh or fetch market data, or how past forecasts are doing.
---

# Daily refresh

1. Call `refresh_data` once. It is safe to repeat, but the data changes at most daily.
2. Read each source's `error`. Report failures by name; the others are still good.
   - If prices failed, ask the user for a CSV file of closing prices (columns `date` and
     `close`, adjusted for splits but not dividends) and pass its text to `import_prices`.
     Never estimate or invent a price.
3. Call `compare_companies` without tickers. This also keeps the day's forecasts for review.
4. Call `review_forecasts`.

## Report

Start with: "An experiment, for fun. Not financial advice."

Then, in a few lines:
- what was updated and what failed;
- forecasts judged since last time, inside or outside their range, and any due without a price;
- each company's five-year range. Do not call a change from yesterday meaningful: these are
  forecasts over years, and most daily changes are noise.

If `ordered_by` says no model has shown skill, say that the order is not a ranking of
prospects.
