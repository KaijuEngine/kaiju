"""Measure E25 correction at identical sample counts, retaining E24 and v1.

Capture TestSelectiveAblation after TestSelectiveComparison with KAIJU_GI_MESH=1.
python -B meshgi/ablation25.py ablation.txt
"""
from ablation24 import analyze
from compare22 import SOLVERS


if __name__ == "__main__":
    analyze(25, __doc__, (SOLVERS[0], "differential", "bypass", "selective"))
