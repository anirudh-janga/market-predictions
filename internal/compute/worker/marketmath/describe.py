"""The calculation that describes all others."""

import json
from dataclasses import dataclass
from importlib.metadata import version

from marketmath.protocol import OPERATIONS, operation, type_name


@dataclass(frozen=True)
class DescribeInput:
    """Nothing is needed."""


@dataclass(frozen=True)
class Described:
    """A calculation and the shape of its input and output, as JSON."""

    name: str
    input: str
    output: str


@dataclass(frozen=True)
class DescribeOutput:
    """The packages in use and the calculations on offer."""

    packages: list[str]
    operations: list[Described]


@operation("describe")
def describe(_: DescribeInput) -> DescribeOutput:
    """List the calculations."""
    packages = [f"{name} {version(name)}" for name in ("numpy", "scipy", "statsmodels", "arch")]
    shapes = [
        Described(
            name, json.dumps(type_name(op.input), sort_keys=True), json.dumps(type_name(op.output), sort_keys=True)
        )
        for name, op in sorted(OPERATIONS.items())
    ]
    return DescribeOutput(packages, shapes)
