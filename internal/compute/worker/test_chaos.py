"""Estimators are tested against processes whose answer is known."""

import math

import numpy as np
import pytest

from marketmath import chaos
from marketmath.protocol import InputError


def compare(values: list[float], **change: int) -> chaos.NonlinearityOutput:
    settings = {"dimension": 2, "exclude": 5, "neighbours": 5, "steps": 4, "surrogates": 39, "seed": 1} | change
    return chaos.nonlinearity(chaos.NonlinearityInput(values, **settings))


def test_a_chaotic_map_is_told_from_its_imitations() -> None:
    x = [0.4]
    for _ in range(599):
        x.append(4 * x[-1] * (1 - x[-1]))
    got = compare(x)
    assert got.p_value == pytest.approx(1 / 40)
    assert got.lyapunov == pytest.approx(math.log(2), abs=0.15)


def test_linear_noise_is_rarely_called_nonlinear() -> None:
    found = 0
    for seed in range(20):
        noise = np.random.default_rng(seed).normal(size=300)
        x = np.convolve(noise, [1, 0.7, 0.4], "valid")
        found += compare(x.tolist()).p_value <= 0.05
    assert found <= 4  # 1 expected; more than 4 has a chance below 0.3%


def test_surrogates_keep_values_and_correlation() -> None:
    x = np.convolve(np.random.default_rng(3).normal(size=1002), [1, 1, 1], "valid")
    y = chaos.surrogate(x, np.random.default_rng(4))
    assert np.array_equal(np.sort(x), np.sort(y))
    assert np.corrcoef(y[1:], y[:-1])[0, 1] == pytest.approx(np.corrcoef(x[1:], x[:-1])[0, 1], abs=0.03)
    assert abs(np.corrcoef(x, y)[0, 1]) < 0.3


def test_same_seed_same_result() -> None:
    x = np.random.default_rng(5).normal(size=200).tolist()
    assert compare(x) == compare(x)
    assert compare(x) != compare(x, seed=2)


@pytest.mark.parametrize("change", [{"dimension": 0}, {"exclude": 200}, {"neighbours": 0}, {"steps": 1}, {"seed": -1}])
def test_bad_settings_are_refused(change: dict[str, int]) -> None:
    with pytest.raises(InputError):
        compare(np.random.default_rng(6).normal(size=200).tolist(), **change)


def test_constant_series_are_refused() -> None:
    with pytest.raises(InputError, match="do not vary"):
        compare([1.0] * 100)
