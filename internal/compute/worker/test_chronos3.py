"""The code around the model is tested with a small one of random weights, so nothing is downloaded."""

import numpy as np
import pytest
import torch
from chronos import Chronos3Pipeline
from chronos.chronos3.config import Chronos3Config
from chronos.chronos3.model import Chronos3Model

from marketmath.protocol import OPERATIONS, InputError
from pretrained import chronos3
from pretrained.chronos3 import SumInput, medians


@pytest.fixture(scope="module")
def model() -> Chronos3Pipeline:
    torch.manual_seed(1)
    patches = {name: 16 for name in ("input_patch_size", "input_patch_stride", "output_patch_size")}
    config = Chronos3Config(
        d_model=32,
        d_kv=8,
        d_ff=64,
        num_layers=2,
        num_heads=4,
        use_aggregation_head=True,
        chronos_config=patches | {"context_length": 256, "quantiles": [q / 10 for q in range(1, 10)]},
    )
    return Chronos3Pipeline(Chronos3Model(config).eval())


def pasts(n: int) -> list[list[float]]:
    rng = np.random.default_rng(n)
    return [(rng.chisquare(21, size=60) / 21).tolist() for _ in range(n)]


def test_a_forecast_does_not_depend_on_the_other_pasts(model: Chronos3Pipeline) -> None:
    several = pasts(5)
    together = medians(model, SumInput(several, 3)).medians
    alone = [medians(model, SumInput([p], 3)).medians[0] for p in several]
    assert together == pytest.approx(alone, rel=1e-4)
    assert len(set(together)) == 5


def test_the_unit_of_a_past_only_scales_its_forecast(model: Chronos3Pipeline) -> None:
    (past,) = pasts(1)
    once, thrice = medians(model, SumInput([past, [3 * x for x in past]], 3)).medians
    assert thrice == pytest.approx(3 * once, rel=1e-3)


@pytest.mark.parametrize("given", [SumInput([], 3), SumInput(pasts(1), 0), SumInput([[1.0, 2.0]], 3)])
def test_bad_input_is_refused(given: SumInput, model: Chronos3Pipeline, monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(chronos3, "pipeline", lambda: model)
    with pytest.raises(InputError):
        chronos3.sum_ahead(given)


def test_the_calculation_is_offered() -> None:
    assert "sum_ahead" in OPERATIONS
