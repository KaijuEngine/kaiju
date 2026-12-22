"""Six-way E25 comparison, including per-step E24 and E25 transfer costs.

From gilab with KAIJU_GI_MESH=1, capture TestSelectiveComparison in matched.txt.
python -B meshgi/compare25.py matched.txt --baseline ../kaiju-gi-24/matched.csv
"""
from compare23 import compare
from compare24 import TRANSFER, WORK, measurements, transfer_summary


SELECTIVE = TRANSFER + " retained_links invalidated_links pruned scanned_links affected_jobs"


def selective_measurements(log, ordered):
    # The sparse update has no additional sampling budget. Check more
    # than the six-way fresh/replay contract for these two solvers.
    def schedule(solver):
        return {(r["scene"], r["path"], r["step"]): tuple(r[k] for k in WORK.split())
                for r in ordered if r["solver"] == solver}
    if schedule("differential") != schedule("selective"):
        raise ValueError("E24/E25 sample counts differ")
    print("Verified matching E24 and E25 hemisphere, direct and discovery counts.")
    measurements(log, ordered, "e24-transfer")
    transfer_summary(log, ordered, "transfer", "DELTA25", "selective", SELECTIVE)


if __name__ == "__main__":
    compare(25, __doc__, selective_measurements)
