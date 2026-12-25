"""Replay one isolated gipeak interval log. No player or device actions.

Core is a simultaneous subset, useful for rejecting a budget. Estimate
charges gross Go allocations across each prepare, including diagnostic
overhead and unrelated activity. Neither is a process residency proof.
Use a fresh process per run and include the complete shutdown drain.
"""
import argparse
import json
from pathlib import Path


PREFIX = "GI_INTERVAL_PEAK "
SHARED = {"cube", "mirror"}
OWNED = {"mesh", "address", "upload", "atlas", "transfer", "staging"}
TOTALS = "Seq Prepare Generation Block Bytes CPU GPU Core Retiring PeakGPU PeakEstimate Allocations Frees Reuses"


def require(ok, message):
    if not ok:
        raise ValueError(message)


def exact(d, names, flags=(), extra=()):
    keys = names.split()
    require(isinstance(d, dict) and set(d) == set(keys).union(flags, extra)
            and all(type(d[k]) is int and 0 <= d[k] < 2**64 for k in keys)
            and all(type(d[k]) is bool for k in flags), "Malformed interval accounting record")


def unique(items):
    obj = dict(items)
    require(len(items) == len(obj), "Duplicate key")
    return obj


def records(lines):
    for line in lines:
        if line.startswith(PREFIX):
            row = json.loads(line[len(PREFIX):], object_pairs_hook=unique)
            validate_fields(row)
            yield row


def validate_fields(row):
    require(isinstance(row, dict), "Expected a peak object")
    event, kind = row.get("Event"), row.get("Kind")
    require(event in ("alloc", "free", "operator", "release", "prepare")
            and isinstance(kind, str) and (not kind or kind in SHARED or kind in OWNED), "Expected event and kind")
    extra = {"prepare": ["Sample"], "operator": ["Build"]}.get(event, [])
    exact(row, TOTALS+" Selector", ["Invalid"], ["Event", "Kind", *extra])
    if event == "operator":
        exact(row["Build"], "Terms Reserved Directory Pages Field Guard Taps", ["Loaded"])
    if event == "prepare":
        exact(row["Sample"], "Mode Sites Donors Updates StartCPU Incoming GrossAlloc IntervalGPU Estimate "
              "HeapBefore HeapAfter StackBefore StackAfter Collections", ["Ready", "Rebuild", "Restored"])


def replay(rows, selector, mirror=True):
    require(selector in (21, 22, 23, 24, 25, 26, 27), "Unknown interval profile")
    device = selector in (23, 25, 27)
    limit = 6_000_000 if selector in (25, 27) else 5_250_000
    live, held, builds, kinds = {}, {}, {}, {}
    retired, prepared = set(), set()
    allocations = frees = gpu_peak = core_peak = estimate = retiring_peak = 0
    index = cpu = start = previous_prepare = 0
    interval_gpu = 0
    releases = []
    disabled = []
    for seq, row in enumerate(rows, 1):
        validate_fields(row)
        event = row["Event"]
        gen, n = row["Generation"], row["Prepare"]
        require(row["Seq"] == seq and row["Selector"] == selector and not row["Invalid"]
                and row["Reuses"] == 0 and n >= max(index, 1), f"Invalid sequence at {seq}")
        if n != index:
            start, index, interval_gpu = cpu, n, sum(b for _, b, _ in live.values())
        block, size, kind = row["Block"], row["Bytes"], row["Kind"]
        extra_host = 0
        if event == "alloc":
            allocations += 1
            require(block == allocations and size and gen not in retired
                    and (gen == 0 and kind in SHARED or kind in OWNED and 0 < gen <= n),
                    f"Bad allocation {block}")
            live[block] = gen, size, kind
            kinds.setdefault(gen, set()).add(kind)
        elif event == "free":
            require(live.pop(block, None) == (gen, size, kind), f"Unmatched free {block}")
            frees += 1
        else:
            require((block, size, kind) == (0, 0, ""), "Unexpected block metadata")
            if event == "operator":
                b = row["Build"]
                terms, capacity = b["Terms"], b["Reserved"]
                require(n == gen and gen not in builds and b["Guard"] > 0 and terms <= limit
                        and capacity == 4*(terms if b["Loaded"] or selector in (24, 26) else limit)
                        and (b["Field"] == b["Taps"] == 0 if device else
                             b["Field"] >= capacity+b["Directory"] and b["Taps"] > 0), "Bad operator")
                held[gen] = b["Field"] + b["Guard"] + b["Taps"]
                extra_host = b["Reserved"] + b["Directory"] if device else 0
                builds[gen] = b
            elif event == "release":
                require(gen in held and gen in prepared and row["CPU"] == 0, "Unknown or premature release")
                del held[gen]
                retired.add(gen)
                releases.append(n)
            elif event == "prepare":
                s = row["Sample"]
                require(n == previous_prepare+1 and s["StartCPU"] == start
                        and s["IntervalGPU"] == interval_gpu
                        and s["Estimate"] == max(row["CPU"], start + s["Incoming"] + s["GrossAlloc"]) + s["IntervalGPU"],
                        "Incorrect allocation estimate")
                previous_prepare = n
                estimate = max(estimate, s["Estimate"])
                if s["Mode"] == 0:
                    require(not s["Ready"] and not s["Rebuild"], "Unexpected disabled preparation")
                    disabled.append(n)
                else:
                    require(s["Mode"] == 1 and s["Ready"] and not s["Restored"] and s["Updates"] > 0
                            and gen in held and s["Rebuild"] == (gen == n)
                            and {"atlas", "upload", "address", "transfer" if device else "staging"} <= kinds.get(gen, set()),
                            "Missing interval publication")
                    b = builds[gen]
                    pages = (s["Sites"]+255)//256 if selector in (24, 26) else 0
                    require(row["CPU"] >= held[gen] and 0 < s["Sites"] <= 40_000 and 0 < s["Donors"] <= 16_384
                            and b["Pages"] == pages and b["Directory"] == 4*(s["Sites"]+1)+24*pages,
                            "Bad interval directory")
                    prepared.add(gen)
            else:
                raise ValueError("Unknown peak event")
        if event not in ("release", "prepare"):
            require(cpu == row["CPU"], "Unexpected CPU transition")
        cpu = row["CPU"]
        gpu = sum(b for _, b, _ in live.values())
        interval_gpu = max(interval_gpu, gpu)
        retiring = sum(b for owner, b, _ in live.values() if owner in retired)
        core = gpu+sum(held.values())+extra_host
        gpu_peak, core_peak, retiring_peak = max(gpu_peak, gpu), max(core_peak, core), max(retiring_peak, retiring)
        require((gpu, retiring, core, gpu_peak, estimate, allocations, frees) ==
                tuple(row[k] for k in "GPU Retiring Core PeakGPU PeakEstimate Allocations Frees".split()),
                f"Ledger mismatch at {seq}")
    require(builds and (SHARED if mirror else {"cube"}) <= kinds.get(0, set()) and not live and not held and prepared == retired
            and row["CPU"] == 0, "Missing resources, publication or teardown")
    return dict(selector=selector, generations=builds, peak_core=core_peak, peak_gpu=gpu_peak,
                peak_retiring=retiring_peak, gross_estimate=estimate, allocations=allocations,
                prepares=previous_prepare, disabled=disabled, releases=releases)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("log", type=Path)
    parser.add_argument("--selector", type=int, required=True)
    parser.add_argument("--no-mirror", action="store_true", help="Windows unmirrored controls")
    args = parser.parse_args()
    if args.no_mirror and args.selector not in (23, 25, 27):
        parser.error("Duo 2 requires the material mirror")
    with args.log.open(encoding="utf8") as stream:
        print(json.dumps(replay(records(stream), args.selector, not args.no_mirror), indent=2))
