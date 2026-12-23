"""The models are tested on data whose parameters are known."""

import math

import numpy as np
import pytest
from scipy.stats import norm

from marketmath import volatility
from marketmath.protocol import InputError
from marketmath.volatility import SimulationInput, SimulationOutput, VolatilityInput


def changing(n: int, seed: int) -> tuple[list[float], float]:
    """Return monthly returns with known changing volatility, and their next standard deviation."""
    rng = np.random.default_rng(seed)
    omega, alpha, gamma, beta = 0.8, 0.05, 0.10, 0.82  # in percent; the variance averages 10
    variance, out = 10.0, []
    for _ in range(n):
        shock = math.sqrt(variance) * rng.normal()
        out.append((0.5 + shock) / 100)
        variance = omega + (alpha + gamma * (shock < 0)) * shock**2 + beta * variance
    return out, math.sqrt(variance) / 100


def test_volatility_is_recovered() -> None:
    misses = []
    for seed in range(8):
        returns, following = changing(3000, seed)
        got = volatility.volatility(VolatilityInput(returns, [1, 600]))
        assert got.fitted
        assert got.persistence == pytest.approx(0.92, abs=0.05)
        assert got.expected[1] == pytest.approx(math.sqrt(10) / 100, rel=0.15)  # the long-run average
        misses.append(got.expected[0] / following - 1)
    assert np.mean(np.abs(misses)) < 0.08


def rising(seed: int) -> list[float]:
    """Return 150 months in which volatility only rises, so that no average exists."""
    values: list[float] = (np.random.default_rng(seed).normal(size=150) * np.linspace(0.001, 0.2, 150)).tolist()
    return values


@pytest.mark.parametrize("seed", range(6))
def test_volatility_that_never_settles_is_a_failed_fit(seed: int) -> None:
    got = volatility.volatility(VolatilityInput(rising(seed), [12, 60]))
    assert not got.fitted
    assert got.expected == [pytest.approx(np.std(rising(seed), ddof=1))] * 2


def test_failures_of_the_search_are_failed_fits(monkeypatch: pytest.MonkeyPatch) -> None:
    def fail(*_: object, **__: object) -> None:
        raise np.linalg.LinAlgError("singular")

    monkeypatch.setattr("arch.univariate.base.ARCHModel.fit", fail)
    assert not volatility.volatility(VolatilityInput(rising(0), [12])).fitted
    assert not simulate(rising(0)).changing_volatility


@pytest.mark.parametrize("seed", range(6))
def test_long_simulations_of_skewed_returns_stay_finite(seed: int) -> None:
    rng = np.random.default_rng(seed)
    skewed = 0.02 - 0.03 * rng.exponential(size=240) * np.exp(np.cumsum(rng.normal(size=240)) / 8)
    got = simulate(skewed.tolist(), months=600, paths=2000)
    assert math.isfinite(got.bands[-1].high)


def simulate(returns: list[float], **change: float) -> SimulationOutput:
    settings = {"growth": 0.005, "months": 36, "paths": 40_000, "seed": 1} | change
    return volatility.simulation(SimulationInput(returns, **settings))  # type: ignore[arg-type]


def test_simulation_of_steady_returns_matches_the_formula() -> None:
    returns = (0.04 * np.random.default_rng(2).normal(size=100)).tolist()
    spread = float(np.std(returns))
    got = simulate(returns)
    assert not got.changing_volatility  # 100 returns are too few for the model
    assert [b.months for b in got.bands] == [12, 24, 36]
    for band in got.bands:
        for value, share in ((band.low, 0.05), (band.middle, 0.5), (band.high, 0.95)):
            exact = 0.005 * band.months + norm.ppf(share) * spread * math.sqrt(band.months)
            assert math.log(value) == pytest.approx(exact, abs=0.01)
    assert got.loss == pytest.approx(norm.cdf(-0.005 * 36 / (spread * 6)), abs=0.01)
    assert 0 < got.fall < 1


def test_simulation_follows_the_current_volatility() -> None:
    returns, following = changing(3000, 3)
    got = simulate(returns, months=1)
    assert got.changing_volatility
    width = math.log(got.bands[0].upper / got.bands[0].lower) / (2 * norm.ppf(0.75))
    assert width == pytest.approx(following, rel=0.2)


def test_same_seed_same_paths() -> None:
    returns, _ = changing(200, 4)
    assert simulate(returns) == simulate(returns)
    assert simulate(returns) != simulate(returns, seed=2)


@pytest.mark.parametrize("change", [{"months": 0}, {"paths": 10}, {"months": 600, "paths": 200_000}, {"seed": -1}])
def test_bad_settings_are_refused(change: dict[str, float]) -> None:
    with pytest.raises(InputError):
        simulate(changing(200, 5)[0], **change)
