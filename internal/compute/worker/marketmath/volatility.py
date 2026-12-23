"""Models of volatility that changes over time, and price paths simulated from them."""

import math
import warnings
from dataclasses import dataclass

import numpy as np
from arch import arch_model
from arch.univariate.base import ARCHModelResult
from arch.utility.exceptions import ConvergenceWarning

from marketmath.checks import Vector, series, within
from marketmath.protocol import operation

FEWEST_RETURNS = 120


@dataclass(frozen=True)
class VolatilityInput:
    """Past returns, one per month, and how many months ahead to look."""

    returns: list[float]
    months: list[int]


@dataclass(frozen=True)
class VolatilityOutput:
    """The standard deviation expected for the monthly returns over each number of months.

    If the model does not fit, `fitted` is false and each figure is that of all past returns.
    """

    expected: list[float]
    fitted: bool
    persistence: float


@operation("volatility")
def volatility(given: VolatilityInput) -> VolatilityOutput:
    """Forecast volatility by the model of Glosten, Jagannathan and Runkle (1993)."""
    returns = series(given.returns, FEWEST_RETURNS, "returns")
    within(len(given.months), 1, 100, "the number of horizons")
    for months in given.months:
        within(months, 1, 600, "each number of months")
    fit = _fit(returns)
    if fit is None:
        return VolatilityOutput([float(returns.std(ddof=1))] * len(given.months), False, 0.0)
    variance = fit.forecast(horizon=max(given.months)).variance.to_numpy()[-1]
    expected = [math.sqrt(variance[:months].mean()) / PERCENT for months in given.months]
    return VolatilityOutput(expected, True, _persistence(fit))


PERCENT = 100
"""The model is fitted to returns in percent, because its search fails on very small numbers."""


HIGHEST_PERSISTENCE = 1 - 1e-6
"""The search stops at a persistence of 1, give or take rounding, if volatility never settles."""


def _fit(returns: Vector) -> ARCHModelResult | None:
    """Fit with one lag of each term, a constant mean and Student-t errors.

    Returns None if the search fails or finds a volatility that never settles.
    """
    model = arch_model(returns * PERCENT, mean="constant", vol="garch", p=1, o=1, q=1, dist="t", rescale=False)
    with warnings.catch_warnings():
        warnings.simplefilter("ignore", ConvergenceWarning)  # the result says so too
        try:
            fit = model.fit(disp="off", show_warning=False)
        except (ArithmeticError, ValueError, np.linalg.LinAlgError):
            return None
    settles = np.all(np.isfinite(fit.params)) and _persistence(fit) < HIGHEST_PERSISTENCE
    return fit if fit.convergence_flag == 0 and settles else None


def _persistence(fit: ARCHModelResult, negative: float = 0.5) -> float:
    """Return the share of a shock to the variance that remains after a month.

    `negative` is the share of the squared shocks that comes from falls.
    """
    p = fit.params
    return float(p["alpha[1]"] + p["gamma[1]"] * negative + p["beta[1]"])


@dataclass(frozen=True)
class SimulationInput:
    """Past log returns, one per month, and the paths to draw.

    `growth` is the average log return per month that the paths are given, in place of the past one.
    """

    returns: list[float]
    growth: float
    months: int
    paths: int
    seed: int


@dataclass(frozen=True)
class Band:
    """Where the value stands after some months, as multiples of the value at the start."""

    months: int
    low: float
    lower: float
    middle: float
    upper: float
    high: float


@dataclass(frozen=True)
class SimulationOutput:
    """Bands hold the 5th, 25th, 50th, 75th and 95th percentile, once a year and at the end.

    `loss` is the share of paths that end below the start. `fall` is the median over the paths of
    the deepest fall from an earlier high.
    """

    bands: list[Band]
    loss: float
    fall: float
    changing_volatility: bool


@operation("simulation")
def simulation(given: SimulationInput) -> SimulationOutput:
    """Draw price paths from past shocks, scaled by the volatility that the model expects.

    This is filtered historical simulation (Barone-Adesi and others, 1999). If the volatility
    model does not fit, past shocks are drawn as they were.
    """
    returns = series(given.returns, 24, "returns")
    within(given.months, 1, 600, "months")
    within(given.paths, 100, 200_000, "paths")
    within(given.months * given.paths, 1, 20_000_000, "months times paths")
    within(given.seed, 0, 2**63 - 1, "seed")
    rng = np.random.default_rng(given.seed)
    fit = _fit(returns) if len(returns) >= FEWEST_RETURNS else None
    draws = None if fit is None else _scaled_shocks(fit, given, rng)
    changing = draws is not None
    if draws is None:
        draws = _plain_shocks(returns, given, rng)

    logs = np.cumsum(given.growth + draws, axis=1)
    highest = np.maximum(np.maximum.accumulate(logs, axis=1), 0)
    falls = 1 - np.exp((logs - highest).min(axis=1))
    years = [*range(12, given.months, 12), given.months]
    levels = np.exp(np.quantile(logs[:, np.array(years) - 1], [0.05, 0.25, 0.5, 0.75, 0.95], axis=0))
    bands = [Band(months, *(float(v) for v in level)) for months, level in zip(years, levels.T, strict=True)]
    return SimulationOutput(bands, float(np.mean(logs[:, -1] < 0)), float(np.median(falls)), changing)


def _plain_shocks(returns: Vector, given: SimulationInput, rng: np.random.Generator) -> Vector:
    drawn: Vector = rng.choice(returns - returns.mean(), size=(given.paths, given.months))
    return drawn


def _scaled_shocks(fit: ARCHModelResult, given: SimulationInput, rng: np.random.Generator) -> Vector | None:
    """Return shocks in turn, or None if the volatility of these past shocks would grow for ever."""
    p = fit.params
    past = np.asarray(fit.resid / fit.conditional_volatility)
    past = (past - past.mean()) / past.std()
    if _persistence(fit, negative=float(np.mean(past**2 * (past < 0)))) >= HIGHEST_PERSISTENCE:
        return None
    drawn = rng.choice(past, size=(given.paths, given.months))
    shock = np.full(given.paths, float(np.asarray(fit.resid)[-1]))
    variance = np.full(given.paths, float(np.asarray(fit.conditional_volatility)[-1]) ** 2)
    out = np.empty_like(drawn)
    for month in range(given.months):
        reaction = p["alpha[1]"] + p["gamma[1]"] * (shock < 0)
        variance = p["omega"] + reaction * shock**2 + p["beta[1]"] * variance
        shock = np.sqrt(variance) * drawn[:, month]
        out[:, month] = shock / PERCENT
    return out
