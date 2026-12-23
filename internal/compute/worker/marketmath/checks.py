"""Rules that several calculations share."""

import numpy as np
from numpy.typing import NDArray

from marketmath.protocol import InputError

Vector = NDArray[np.float64]


def series(values: list[float], at_least: int, name: str = "values") -> Vector:
    """Return the values as an array, if there are enough and they are not all the same."""
    x = np.asarray(values, dtype=float)
    if len(x) < at_least:
        raise InputError(f"{name}: {len(x)} are too few; at least {at_least} are needed")
    if x.min() == x.max():
        raise InputError(f"{name}: they do not vary")
    return x


def within(value: int, low: int, high: int, name: str) -> None:
    """Refuse a setting outside its range."""
    if not low <= value <= high:
        raise InputError(f"{name} must be from {low} to {high}, not {value}")
