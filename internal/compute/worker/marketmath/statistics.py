"""Statistics that allow for overlapping, autocorrelated observations."""

import math
from dataclasses import dataclass

import numpy as np
import statsmodels.api as sm
from scipy.stats import norm
from statsmodels.tsa.stattools import adfuller

from marketmath.checks import series, within
from marketmath.protocol import InputError, operation


@dataclass(frozen=True)
class RegressionInput:
    """The outcome, one list per predictor, and the lags up to which errors may be correlated."""

    outcome: list[float]
    predictors: list[list[float]]
    lags: int


@dataclass(frozen=True)
class RegressionOutput:
    """The intercept comes first in each list. The p-values are two-sided."""

    coefficients: list[float]
    standard_errors: list[float]
    p_values: list[float]
    r_squared: float


@operation("regression")
def regression(given: RegressionInput) -> RegressionOutput:
    """Fit by least squares, with Newey-West standard errors."""
    width = len(given.predictors) + 1
    y = series(given.outcome, max(2 * (given.lags + 1), width + 2), "outcome")
    within(given.lags, 0, len(y) // 2 - 1, "lags")
    x, back = np.ones((len(y), width)), np.eye(width)
    for i, values in enumerate(given.predictors, start=1):
        if len(values) != len(y):
            raise InputError(f"predictor {i} has {len(values)} values for {len(y)} outcomes")
        column = series(values, 1, f"predictor {i}")
        # Large units would hide the intercept, so the fit uses units of one standard deviation.
        centre, spread = column.mean(), column.std()
        x[:, i] = (column - centre) / spread
        back[i, i], back[0, i] = 1 / spread, -centre / spread
    if np.linalg.matrix_rank(x) < width:
        raise InputError("the predictors repeat each other")
    fit = sm.OLS(y, x).fit(cov_type="HAC", cov_kwds={"maxlags": given.lags, "use_correction": False})
    coefficients = back @ fit.params
    errors = np.sqrt(np.diag(back @ fit.cov_params() @ back.T))
    p_values = 2 * norm.sf(np.abs(coefficients) / errors)
    return RegressionOutput(coefficients.tolist(), errors.tolist(), p_values.tolist(), float(fit.rsquared))


@dataclass(frozen=True)
class MeanInput:
    """Values, and the lags up to which they may be correlated."""

    values: list[float]
    lags: int


@dataclass(frozen=True)
class MeanOutput:
    """The p-value is one-sided: the chance of such a mean if the true one is at most zero."""

    mean: float
    standard_error: float
    p_value: float


@operation("mean_above_zero")
def mean_above_zero(given: MeanInput) -> MeanOutput:
    """Test whether a mean is above zero, by the method of Newey and West."""
    fit = regression(RegressionInput(given.values, [], given.lags))
    mean, error = fit.coefficients[0], fit.standard_errors[0]
    if not error > 0:
        raise InputError("the variance of the mean is not positive")
    return MeanOutput(mean, error, float(norm.sf(mean / error)))


@dataclass(frozen=True)
class ReversionInput:
    """A series such as a valuation ratio, one value per period."""

    values: list[float]


@dataclass(frozen=True)
class ReversionOutput:
    """Reverts is false when a random walk explains the series; half_life is then 0 and means nothing."""

    persistence: float
    statistic: float
    p_value: float
    reverts: bool
    half_life: float


@operation("reversion")
def reversion(given: ReversionInput) -> ReversionOutput:
    """Measure how fast a series returns to its average, if it does at all.

    Least squares underestimates the persistence in short samples. The estimate is corrected by
    the approximation of Kendall (1954). The test is that of Dickey and Fuller.
    """
    x = series(given.values, 31)
    x = (x - x.mean()) / x.std()  # changes no result, and keeps large units from hiding the intercept
    series(x[:-1].tolist(), 30, "values before the last")
    n = len(x) - 1
    fit = sm.OLS(x[1:], sm.add_constant(x[:-1], has_constant="add")).fit()
    if not fit.bse[1] > 0:
        raise InputError("the series has no noise to test against")
    slope = float(fit.params[1])
    persistence = slope + (1 + 3 * slope) / n
    statistic, p_value, _, _, critical = adfuller(x, maxlag=0, regression="c", autolag=None)[:5]
    reverts = bool(statistic < critical["5%"]) and 0 < persistence < 1
    half_life = math.log(0.5) / math.log(persistence) if reverts else 0.0
    return ReversionOutput(persistence, float(statistic), float(p_value), reverts, half_life)
