"""The protocol between the Go program and this worker."""

import dataclasses
import json
import math
import sys
import traceback
import types
from collections.abc import Callable
from typing import Any, TextIO, get_args, get_origin, get_type_hints

PROTOCOL = 1


class InputError(ValueError):
    """The input breaks a rule. The message is meant for the user."""


@dataclasses.dataclass(frozen=True)
class Operation:
    """A calculation with the dataclasses of its input and its output."""

    run: Callable[[Any], Any]
    input: type
    output: type


OPERATIONS: dict[str, Operation] = {}


def operation(name: str) -> Callable[[Callable[[Any], Any]], Callable[[Any], Any]]:
    """Register a function that takes one dataclass and returns another."""

    def register(run: Callable[[Any], Any]) -> Callable[[Any], Any]:
        hints = get_type_hints(run)
        output = hints.pop("return")
        (given,) = hints.values()
        OPERATIONS[name] = Operation(run, given, output)
        return run

    return register


def decode(kind: Any, value: Any, where: str = "input") -> Any:
    """Build a value of the given type, refusing whatever does not fit it exactly."""
    if dataclasses.is_dataclass(kind) and isinstance(kind, type):
        return _decode_object(kind, value, where)
    if get_origin(kind) is list:
        if not isinstance(value, list):
            raise InputError(f"{where} must be a list")
        (item,) = get_args(kind)
        return [decode(item, v, f"{where}[{i}]") for i, v in enumerate(value)]
    if kind is float and type(value) in (int, float) and math.isfinite(value):
        return float(value)
    if kind in (int, bool, str) and type(value) is kind:
        return value
    raise InputError(f"{where} must be of type {type_name(kind)}")


def _decode_object(kind: type, value: Any, where: str) -> Any:
    if not isinstance(value, dict):
        raise InputError(f"{where} must be an object")
    hints = get_type_hints(kind)
    if unknown := value.keys() - hints.keys():
        raise InputError(f"{where} has unknown fields: {', '.join(sorted(unknown))}")
    if missing := hints.keys() - value.keys():
        raise InputError(f"{where} lacks fields: {', '.join(sorted(missing))}")
    return kind(**{name: decode(hint, value[name], f"{where}.{name}") for name, hint in hints.items()})


def type_name(kind: Any) -> Any:
    """Describe a type in the words that the Go program compares with its own."""
    if dataclasses.is_dataclass(kind) and isinstance(kind, type):
        return {name: type_name(hint) for name, hint in get_type_hints(kind).items()}
    if get_origin(kind) is list:
        return [type_name(get_args(kind)[0])]
    if isinstance(kind, types.UnionType):
        raise TypeError("optional fields are not part of the protocol")
    return kind.__name__


def answer(line: str) -> dict[str, Any]:
    """Answer one request. Every failure becomes an error response."""
    request_id = None
    try:
        request = json.loads(line)
        if not isinstance(request, dict):
            raise InputError("a request must be an object")
        request_id = request.get("id")
        if request.get("protocol") != PROTOCOL:
            raise InputError(f"protocol must be {PROTOCOL}")
        name = request.get("op")
        if not isinstance(name, str) or name not in OPERATIONS:
            raise InputError(f"unknown calculation {name!r}")
        op = OPERATIONS[name]
        result = op.run(decode(op.input, request.get("input")))
        return {"id": request_id, "output": dataclasses.asdict(result)}
    except (InputError, json.JSONDecodeError) as e:
        return {"id": request_id, "error": {"kind": "input", "message": str(e)}}
    except Exception as e:  # noqa: BLE001 - the worker must outlive any calculation
        traceback.print_exc(file=sys.stderr)
        return {"id": request_id, "error": {"kind": "internal", "message": f"{type(e).__name__}: {e}"}}


def encode(response: dict[str, Any]) -> str:
    """Write a response on one line. What JSON cannot hold, such as NaN, becomes an error."""
    try:
        return json.dumps(response, allow_nan=False)
    except (TypeError, ValueError) as e:
        error = {"kind": "internal", "message": f"the result cannot be sent: {e}"}
        return json.dumps({"id": response["id"], "error": error})


def serve(requests: TextIO, responses: TextIO) -> None:
    """Answer requests in order until the input ends."""
    for line in requests:
        print(encode(answer(line)), file=responses, flush=True)
