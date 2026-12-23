"""Summarize complete mirrored Android blocks without filling missing trials."""
import argparse
import json
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import measure


def summarize(folder):
    result = {}
    for route in ("tour", "idle"):
        for trial in range(3):
            order = measure.MODES if trial % 2 == 0 else measure.MODES[::-1]
            paths = [folder / f"{route}-{trial}-{slot}-{mode}.csv"
                     for slot, mode in enumerate(order + order[::-1])]
            rows = {}
            for mode, path in zip(order + order[::-1], paths):
                if not path.exists():
                    continue
                data = measure.read(path)
                meta = path.read_text().splitlines()[0]
                if not meta.startswith(f"# mode={mode} route={route} "):
                    raise ValueError(path.name)
                if any(r["sequence"] != 33+i or r["tick"] != 34+i for i, r in enumerate(data)):
                    raise ValueError(f"Unexpected sequence in {path.name}")
                rows.setdefault(mode, []).extend(data)
            if not rows:
                continue
            complete = all(p.exists() for p in paths)
            entry = {"complete": complete, "modes": {}}
            for mode, data in rows.items():
                stats = {"samples": len(data),
                         "absolute_ms": {k: measure.stats([r[k] for r in data]) for k in measure.COLS}}
                if complete:
                    stats["increment_ms"] = {
                        k: measure.stats([a[k]-b[k] for a, b in zip(data, rows["off"])])
                        for k in measure.COLS}
                entry["modes"][mode] = stats
            result[f"{route}-{trial}"] = entry
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    print(json.dumps(summarize(parser.parse_args().folder), indent=2))
