"""Statistics that allow for overlapping, autocorrelated observations."""

from dataclasses import dataclass

import numpy as np
import statsmodels.api as sm
from scipy.stats import norm

from marketmath.checks import series, within
from marketmath.protocol import InputError, operation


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
    y = series(given.values, max(2 * (given.lags + 1), 3))
    within(given.lags, 0, len(y) // 2 - 1, "lags")
    fit = sm.OLS(y, np.ones(len(y))).fit(cov_type="HAC", cov_kwds={"maxlags": given.lags, "use_correction": False})
    mean, error = float(fit.params[0]), float(fit.bse[0])
    if not error > 0:
        raise InputError("the variance of the mean is not positive")
    return MeanOutput(mean, error, float(norm.sf(mean / error)))
