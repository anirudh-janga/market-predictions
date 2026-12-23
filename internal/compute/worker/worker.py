# /// script
# requires-python = ">=3.12"
# dependencies = ["numpy==2.5.5", "scipy==1.18.1", "statsmodels==0.15.0", "arch==9.0.0"]
# ///
"""Calculations for marketpred: one JSON request per line in, one JSON response per line out."""

import os
import signal
import sys

# An interrupt at the terminal reaches this process too. The Go program decides when it stops.
signal.signal(signal.SIGINT, signal.SIG_IGN)

from marketmath import chaos, describe, protocol, statistics, volatility  # importing registers calculations

__all__ = ["chaos", "describe", "statistics", "volatility"]

if __name__ == "__main__":
    # Libraries may print. Only responses may reach the real standard output.
    responses = os.fdopen(os.dup(sys.stdout.fileno()), "w", encoding="utf-8")
    os.dup2(sys.stderr.fileno(), sys.stdout.fileno())
    protocol.serve(sys.stdin, responses)
