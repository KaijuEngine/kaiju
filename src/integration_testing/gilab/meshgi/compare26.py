"""Compare the frozen solver and E22 through E26 on the same 14 trajectories.

From gilab with KAIJU_GI_MESH=1, capture TestIndexedComparison in matched.txt.
python -B meshgi/compare26.py matched.txt --baseline ../kaiju-gi-25/matched.csv
"""
from compare23 import compare
from compare24 import WORK, measurements, transfer_summary
from compare25 import SELECTIVE


INDEXED = SELECTIVE + " ray_checks ray_slots camera_checks index_bytes index_fallbacks"


def indexed_measurements(log, ordered):
    # The bridge has analytical shutters. Only the separate rigid workloads
    # refit triangles and permit different discovery counts.
    def schedule(solver):
        return {(r["scene"], r["path"], r["step"]): tuple(r[k] for k in WORK.split())
                for r in ordered if r["solver"] == solver}
    if schedule("differential") != schedule("selective"):
        raise ValueError("E24/E25 sample counts differ on the bridge")
    controls = (r for r in ordered if r["solver"] == "selective")
    indexed = (r for r in ordered if r["solver"] == "indexed")
    for control, row in zip(controls, indexed, strict=True):
        for field in row.keys() - {"solver", "ms", "bytes"}:
            if row[field] != control[field]:
                raise ValueError(f"E25/E26 bridge mismatch in {field} at {row}")
    print("Verified matching E24, E25 and E26 hemisphere, direct and discovery counts.")
    measurements(log, ordered, "e24-transfer")
    transfer_summary(log, ordered, "e25-transfer", "DELTA25", "selective", SELECTIVE)
    transfer_summary(log, ordered, "transfer", "DELTA26", "indexed", INDEXED)


if __name__ == "__main__":
    compare(26, __doc__, indexed_measurements)
