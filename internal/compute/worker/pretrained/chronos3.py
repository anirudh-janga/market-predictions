"""Forecasts by Chronos-3, as registered in docs/PREREGISTRATION.md."""

from dataclasses import dataclass
from functools import cache

import numpy as np
from chronos import Chronos3Pipeline
from huggingface_hub import snapshot_download
from huggingface_hub.errors import LocalEntryNotFoundError

from marketmath.checks import series, within
from marketmath.protocol import InputError, operation

MODEL = "amazon/chronos-3-small"
REVISION = "970fce788f2d59b637d65c748afc6e6ee580a14c"
FILES = ["config.json", "model.safetensors"]


@dataclass(frozen=True)
class SumInput:
    """Pasts of any length, oldest first, and the number of steps to add up after each."""

    pasts: list[list[float]]
    steps: int


@dataclass(frozen=True)
class SumOutput:
    """The median forecast of each sum."""

    medians: list[float]


@operation("sum_ahead")
def sum_ahead(given: SumInput) -> SumOutput:
    """Forecast the sum of the next steps of each past."""
    within(given.steps, 1, 12, "steps")
    if not given.pasts:
        raise InputError("pasts: at least one is needed")
    return medians(pipeline(), given)


def medians(model: Chronos3Pipeline, given: SumInput) -> SumOutput:
    """Forecast with the model given."""
    pasts = [series(past, 24, f"pasts[{i}]").astype(np.float32) for i, past in enumerate(given.pasts)]
    # Without cross_learning=False the pasts would inform one another, a later one an earlier one too.
    forecasts, _ = model.predict_quantiles(
        pasts, prediction_length=given.steps, quantile_levels=[0.5], aggregation="sum", cross_learning=False
    )
    return SumOutput([float(f.item()) for f in forecasts])


@cache
def pipeline() -> Chronos3Pipeline:
    """Load the model, which is downloaded once."""
    try:
        path = snapshot_download(MODEL, revision=REVISION, allow_patterns=FILES, local_files_only=True)
    except LocalEntryNotFoundError:
        path = snapshot_download(MODEL, revision=REVISION, allow_patterns=FILES)
    return Chronos3Pipeline.from_pretrained(path, device_map="cpu")
