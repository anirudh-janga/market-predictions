"""Tests of the protocol."""

import io
import json
import math
from dataclasses import dataclass

import numpy as np
import pytest

from marketmath import protocol


@dataclass(frozen=True)
class Point:
    x: float
    n: int


@dataclass(frozen=True)
class Shape:
    name: str
    closed: bool
    points: list[Point]


GOOD = {"name": "line", "closed": False, "points": [{"x": 1, "n": 2}]}


def test_decode_builds_nested_values() -> None:
    assert protocol.decode(Shape, GOOD) == Shape("line", False, [Point(1.0, 2)])


@pytest.mark.parametrize(
    ("change", "message"),
    [
        ({"name": 3}, "input.name must be of type str"),
        ({"closed": 1}, "input.closed must be of type bool"),
        ({"points": [{"x": math.inf, "n": 2}]}, r"input.points\[0\].x must be of type float"),
        ({"points": [{"x": 1, "n": True}]}, r"input.points\[0\].n must be of type int"),
        ({"points": [{"x": 1}]}, "lacks fields: n"),
        ({"points": {}}, "input.points must be a list"),
        ({"extra": 1}, "unknown fields: extra"),
    ],
)
def test_decode_refuses(change: dict[str, object], message: str) -> None:
    with pytest.raises(protocol.InputError, match=message):
        protocol.decode(Shape, GOOD | change)


def test_results_that_json_cannot_hold_become_errors() -> None:
    for value in (np.int64(1), np.zeros(2), math.nan):
        assert json.loads(protocol.encode({"id": 1, "output": value}))["error"]["kind"] == "internal"


def test_serve_answers_every_line(monkeypatch: pytest.MonkeyPatch) -> None:
    def broken(point: Point) -> Point:
        return Point(1 / point.x if point.n else math.nan, point.n)

    monkeypatch.setitem(protocol.OPERATIONS, "invert", protocol.Operation(broken, Point, Point))
    lines = [
        "not json",
        "[]",
        json.dumps({"protocol": 2, "id": 1, "op": "invert"}),
        json.dumps({"protocol": 1, "id": 2, "op": "invert", "input": {"x": 0, "n": 1}}),
        json.dumps({"protocol": 1, "id": 3, "op": "invert", "input": {"x": 1, "n": 0}}),
        json.dumps({"protocol": 1, "id": 4, "op": "invert", "input": {"x": 2, "n": 1}}),
    ]
    out = io.StringIO()
    protocol.serve(io.StringIO("\n".join(lines)), out)
    answers = [json.loads(line) for line in out.getvalue().splitlines()]
    assert [a.get("error", {}).get("kind") for a in answers] == [
        "input",
        "input",
        "input",
        "internal",
        "internal",
        None,
    ]
    assert answers[-1] == {"id": 4, "output": {"x": 0.5, "n": 1}}
