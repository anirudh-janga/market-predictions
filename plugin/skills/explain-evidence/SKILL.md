---
name: explain-evidence
description: Explain how well marketpred's models did when tested on history, including those from game theory, and what the evidence grades mean. Use when the user asks whether the predictions work, how confident or accurate a model is, or why a grade is low.
---

# Explain the evidence

1. Call `show_evidence`. For how forecasts did since they were made, also call
   `review_forecasts`.
2. Lead with `summary`: how many tests support a model. Do not soften it.

## What the fields mean

- **Grade**: A strong, B moderate, C weak, D not supported, - untested.
- **R²**: the share of the baseline's squared error that the model removed. Below zero, the
  model was worse than its baseline. The baselines differ:
  - market models (cape, regime, neighbours, equal-weight, hedge, minimax-regret): the
    average return so far;
  - company-picking models (value, profitability, investment, momentum and their
    combinations): the market's own return;
  - volatility models (ewma, three-windows): the average movement over five years. They say how
    much a price moves, never which way;
  - anything else: say "its baseline" and look it up in `docs/PREREGISTRATION.md`.
- **to 2006 / since**: models were developed on the first period, then tested once on the
  second. A model that failed the first was not always tested on the second. A model that did well
  only in the first most likely fitted noise.
- **scores** of `review_forecasts`: each method and version beside the plain average, on the same
  forecasts. This is the only evidence about single companies.
- **nonlinear_structure**: whether the market shows the kind of structure chaos theory needs.

## Take care

- A failed test does not prove that a model is useless. Returns over a
  month are mostly noise, so the tests can miss small effects.
- One good number among many tests is expected by chance. The grades allow for this.
- Do not search for a horizon or period in which a model looks good.
- Methods and limits: `docs/PREREGISTRATION.md` and `docs/EVIDENCE.md` in the repository.
