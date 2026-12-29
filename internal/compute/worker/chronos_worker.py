# /// script
# requires-python = ">=3.12"
# dependencies = ["chronos-forecasting==3.0.0", "numpy==2.5.5", "torch==2.16.0"]
#
# [tool.uv.sources]
# torch = { index = "pytorch-cpu", marker = "sys_platform == 'linux'" }
#
# [[tool.uv.index]]
# name = "pytorch-cpu"
# url = "https://download.pytorch.org/whl/cpu"
# explicit = true
# ///
"""Forecasts by Chronos-3 for marketpred, over the protocol of worker.py.

It downloads the model on first use, to the directory in HF_HOME, and sends nothing but that request."""

import os
import signal
import sys

# An interrupt at the terminal reaches this process too. The Go program decides when it stops.
signal.signal(signal.SIGINT, signal.SIG_IGN)
os.environ["HF_HUB_DISABLE_TELEMETRY"] = "1"  # read when the libraries are imported

from marketmath import protocol
from pretrained import chronos3  # importing registers the calculation

__all__ = ["chronos3"]

if __name__ == "__main__":
    # Libraries may print. Only responses may reach the real standard output.
    responses = os.fdopen(os.dup(sys.stdout.fileno()), "w", encoding="utf-8")
    os.dup2(sys.stderr.fileno(), sys.stdout.fileno())
    protocol.serve(sys.stdin, responses)
