"""Estimates from the theory of nonlinear dynamics.

They give a number for any series, noise included. A value means something only next to the
same estimate on random series that share the values and the linear correlation.
"""

import math
from dataclasses import dataclass

import numpy as np
from numpy.lib.stride_tricks import sliding_window_view
from scipy.spatial.distance import cdist

from marketmath.checks import Vector, series, within
from marketmath.protocol import InputError, operation

MAX_VALUES = 5000
"""The distances between all pairs of points must fit in memory."""


@dataclass(frozen=True)
class EntropyInput:
    """A series, and how many successive values form a pattern."""

    values: list[float]
    order: int


@dataclass(frozen=True)
class EntropyOutput:
    """1 for pure noise, 0 for a series that always rises."""

    entropy: float


@operation("permutation_entropy")
def permutation_entropy(given: EntropyInput) -> EntropyOutput:
    """Measure how evenly the orderings of successive values occur (Bandt and Pompe, 2002)."""
    within(given.order, 2, 7, "order")
    x = series(given.values, given.order + 1)
    patterns = np.argsort(sliding_window_view(x, given.order), axis=1, kind="stable")
    _, counts = np.unique(patterns, axis=0, return_counts=True)
    share = counts / counts.sum()
    entropy = -float(np.sum(share * np.log(share))) / math.log(math.factorial(given.order))
    return EntropyOutput(abs(entropy))


@dataclass(frozen=True)
class MemoryInput:
    """A series, and the sizes of the boxes in which trends are removed."""

    values: list[float]
    boxes: list[int]


@dataclass(frozen=True)
class MemoryOutput:
    """About 0.5 without memory, above when moves persist, below when they reverse."""

    exponent: float


@operation("long_memory")
def long_memory(given: MemoryInput) -> MemoryOutput:
    """Estimate long memory by detrended fluctuation analysis (Peng and others, 1994)."""
    x = series(given.values, 16)
    if len(set(given.boxes)) < 2:
        raise InputError("boxes: at least two different sizes are needed")
    for size in given.boxes:
        within(size, 4, len(x) // 2, "each box size")
    profile = np.cumsum(x - x.mean())
    fluctuations = [_fluctuation(profile, size) for size in given.boxes]
    if min(fluctuations) <= 0:
        raise InputError("the series does not fluctuate in some boxes")
    slope = np.polynomial.Polynomial.fit(np.log(given.boxes), np.log(fluctuations), 1).convert().coef[1]
    return MemoryOutput(float(slope))


def _fluctuation(profile: Vector, size: int) -> float:
    boxes = profile[: len(profile) // size * size].reshape(-1, size)
    index = np.arange(size) - (size - 1) / 2
    centred = boxes - boxes.mean(axis=1, keepdims=True)
    slopes = centred @ index / (index @ index)
    return float(np.sqrt(np.mean((centred - np.outer(slopes, index)) ** 2)))


@dataclass(frozen=True)
class NonlinearityInput:
    """A series and the settings of the comparison.

    Points are made of `dimension` successive values. Points fewer than `exclude` steps apart are
    not neighbours. `steps` is how long the separation of neighbours is followed.
    """

    values: list[float]
    dimension: int
    exclude: int
    neighbours: int
    steps: int
    surrogates: int
    seed: int


@dataclass(frozen=True)
class NonlinearityOutput:
    """The p-value is the chance of predicting this well if there were only linear correlation."""

    prediction_error: float
    surrogate_error: float
    p_value: float
    lyapunov: float
    surrogate_lyapunov_low: float
    surrogate_lyapunov_high: float


@operation("nonlinearity")
def nonlinearity(given: NonlinearityInput) -> NonlinearityOutput:
    """Ask whether similar moments predict the next value better than in linear imitations."""
    within(given.dimension, 1, 10, "dimension")
    within(given.exclude, 1, MAX_VALUES, "exclude")
    within(given.surrogates, 19, 999, "surrogates")
    within(given.seed, 0, 2**63 - 1, "seed")
    x = series(given.values, max(8, given.dimension + 2 * given.exclude + 1))
    if len(x) > MAX_VALUES:
        raise InputError(f"values: {len(x)} are too many; at most {MAX_VALUES} can be compared")
    points = len(x) - given.dimension
    within(given.neighbours, 1, points - 2 * given.exclude, "neighbours")
    within(given.steps, 2, points - 2 * given.exclude - 1, "steps")

    rng = np.random.default_rng(given.seed)
    error, exponent = _describe(x, given)
    others = np.array([_describe(surrogate(x, rng), given) for _ in range(given.surrogates)])
    low, high = np.quantile(others[:, 1], [0.025, 0.975])
    p_value = (1 + np.sum(others[:, 0] <= error)) / (1 + given.surrogates)
    return NonlinearityOutput(error, float(np.median(others[:, 0])), float(p_value), exponent, float(low), float(high))


def _describe(x: Vector, given: NonlinearityInput) -> tuple[float, float]:
    """Return the error of forecasts from neighbours, and the Lyapunov exponent."""
    points = sliding_window_view(x[:-1], given.dimension)
    distance = cdist(points, points, "sqeuclidean")
    index = np.arange(len(points))
    allowed = np.where(np.abs(index[:, None] - index) < given.exclude, np.inf, distance)
    following = x[given.dimension :]
    forecast = _nearest(allowed, given.neighbours) @ following / given.neighbours
    error = float(np.mean((following - forecast) ** 2))
    return error, _separation(distance, allowed.argmin(axis=1), given.steps)


def _nearest(distance: Vector, k: int) -> Vector:
    """Mark the k nearest points of each row with 1. Of equally near ones the earliest count."""
    furthest = np.partition(distance, k - 1, axis=1)[:, k - 1 : k]
    closer, tied = distance < furthest, distance == furthest
    wanted = k - closer.sum(axis=1, keepdims=True)
    chosen: Vector = (closer | tied & (np.cumsum(tied, axis=1) <= wanted)).astype(float)
    return chosen


def _separation(distance: Vector, partner: np.ndarray[tuple[int], np.dtype[np.intp]], steps: int) -> float:
    """Return how fast neighbours separate per step (Rosenstein, Collins and De Luca, 1993)."""
    index = np.arange(len(distance))
    logs = []
    for step in range(steps):
        inside = np.maximum(index, partner) + step < len(distance)
        apart = distance[index[inside] + step, partner[inside] + step]
        if not np.any(apart > 0):
            raise InputError(f"no separate points remain after {step} steps")
        logs.append(np.mean(np.log(apart[apart > 0])) / 2)
    return float(np.polynomial.Polynomial.fit(np.arange(steps), logs, 1).convert().coef[1])


def surrogate(x: Vector, rng: np.random.Generator, iterations: int = 200) -> Vector:
    """Return a random series with the values and nearly the spectrum of x (Schreiber and Schmitz, 1996)."""
    ordered, amplitudes = np.sort(x), np.abs(np.fft.rfft(x))
    y, before = rng.permutation(x), None
    for _ in range(iterations):
        phases = np.angle(np.fft.rfft(y))
        order = np.argsort(np.fft.irfft(amplitudes * np.exp(1j * phases), len(x)), kind="stable")
        if before is not None and np.array_equal(order, before):
            break
        y = np.empty_like(ordered)
        y[order] = ordered
        before = order
    return y
