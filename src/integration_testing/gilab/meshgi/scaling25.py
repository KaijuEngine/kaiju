"""Analyze Experiment 25 in the desktop or Android logs directory.

Use the desktop commands in scaling24.py with the following changes:
- Set $out to kaiju-gi-25 and include 25 at the end of the solver loop.
- Set $env:KAIJU_GI_SELECTIVE=[string][int]($id -eq 25) in that loop.
- With the E25 flags enabled, capture TestMeshRelightQuality as relight.txt.
- Clear KAIJU_GI_SELECTIVE with the other flags. Run scaling25.py.

Use --relight to analyze the standalone gallery lamp test alone.
"""
from argparse import ArgumentParser
from pathlib import Path
from statistics import mean

from compare25 import SELECTIVE
from scaling22 import records, total
from scaling23 import analyze_logs, verify
from scaling24 import compact, summarize_transfer
from summarize import save


def relight(extra=()):
    if "\nPASS\n" not in Path("relight.txt").read_text():
        raise ValueError("Relight quality run did not pass")
    modes = ("e21", "e22", "e23", "bypass", "e24", "bypass25", "e25") + extra
    rows = records("relight", "QUALITY", "solver step hits missed mae reference estimate noise", 8 * len(modes))
    summary, reference = [], {}
    for solver in modes:
        group = [r for r in rows if r["solver"] == solver]
        if [int(r["step"]) for r in group] != list(range(15, 121, 15)):
            raise ValueError(f"Incomplete relight path for {solver}")
        for r in group:
            first = reference.setdefault(r["step"], r)
            for k in ("hits", "reference", "noise"):
                verify(float(r[k]), float(first[k]), "relight " + k)
        summary.append(dict(solver=solver, mae=mean(float(r["mae"]) for r in group),
                            brightness=total(group, "estimate") / total(group, "reference"),
                            noise=mean(float(r["noise"]) for r in group)))
    save("relight", rows)
    save("relight-summary", summary)


def main():
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--relight", action="store_true")
    if parser.parse_args().relight:
        relight()
        return
    samples, gates = analyze_logs(25)
    compact(samples, gates, ("e23", "e24", "e25"))
    keys, count = "label triangles instances step", 7 * 161 + 3 * 256 + 8 * 64 + 448
    summarize_transfer("TRANSFER24", keys, "e24-transfer-scale", count)
    summarize_transfer("LOCAL24", "rooms trial step", "e24-transfer-local", 4 * 3 * 64)
    rows = summarize_transfer("TRANSFER25", keys, "transfer-scale", count, "e25", SELECTIVE)
    local = summarize_transfer("LOCAL25", "rooms trial step", "transfer-local", 4 * 3 * 64,
                               "e25", SELECTIVE)
    for name, group in (("rigid", [r for r in rows if r["label"] == "rigid"]), ("local", local)):
        if len(group) != (64 if name == "rigid" else 768):
            raise ValueError(f"Unexpected {name} count")
        for counter in ("retained_links", "corrected"):
            n = sum(int(r[counter]) > 0 for r in group)
            print(f"{name} {counter}: {n}/{len(group)} updates")
        retained = sum(int(r["retained_links"]) > 0 and int(r["rebuilt"]) == 0 for r in group)
        gates.append(dict(solver="e25", test=name + "_persistent", passed=retained == len(group),
                          observed=retained, target=f"links retained on all {len(group)} refits"))
    save("scaling-gates", gates)
    if Path("relight.txt").exists():
        relight()


if __name__ == "__main__":
    main()
