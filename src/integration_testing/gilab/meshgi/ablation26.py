"""Measure E26 correction at identical sample counts alongside E25 and v1.

Capture TestIndexedAblation after TestIndexedComparison with KAIJU_GI_MESH=1.
python -B meshgi/ablation26.py ablation.txt
"""
from ablation24 import analyze
from compare22 import SOLVERS


if __name__ == "__main__":
    analyze(26, __doc__, (SOLVERS[0], "selective", "bypass", "indexed"))
