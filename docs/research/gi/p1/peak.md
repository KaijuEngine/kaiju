# P1 memory diagnostic

The [`gipeak` build](../../../../src/rendering/surface_gi_peak.go) estimates the peak cost of preparing the surface field and measures the Vulkan buffer allocations it can identify. It stops the Go runtime twice per preparation and logs on the render thread. **Exclude every `gipeak` run from timing and image verdicts.** The ordinary executable compiles out all three hooks. No device, frame or shader settings are changed by the renderer diagnostic.

## Desktop reproduction

Use a fresh checkout-matched Gallery created with `--door` as in the [runbook](../../../../tools/gi-production/PLAY.md#reproduce-the-resumed-gallery). Use the dedicated project name below and stop after authoring. The [archive builder](../../../../tools/gi-production/android/archive.go) replaces this copy's executable and game.dat. Keep the scoring project and output separate. Run from the checkout root.

```powershell
$project = (Resolve-Path .cache/afterlight-peak).Path
Push-Location src
try {
    go run -tags=editor,debug,rawsrc,filedrop ../tools/gi-production/android/archive.go $project surfacegi uniformmaps gipeak
    if ($LASTEXITCODE) { throw 'Diagnostic build failed' }
} finally {
    Pop-Location
}
Get-FileHash "$project/build/game.exe", "$project/build/game.dat"
@'
import json, os, pathlib, subprocess, sys
project = pathlib.Path(sys.argv[1])
out = project / "peak-evidence"
out.mkdir()
for arm in ("tour", "ordinary", "pressure"):
    env = dict(os.environ, AFTERLIGHT_PRESSURE="1" if arm == "pressure" else "0",
               AFTERLIGHT_ROUTE="tour" if arm == "tour" else "door",
               AFTERLIGHT_RECEIVER="adaptive",
               AFTERLIGHT_SAMPLER="temporal16" if arm == "tour" else "orders16",
               AFTERLIGHT_SUBDIVISIONS="6", AFTERLIGHT_MODE="shared",
               AFTERLIGHT_MEASURE=str(out / (arm + "-unscored.csv")))
    for key in ("AFTERLIGHT_CAPTURE", "AFTERLIGHT_SUSTAIN"):
        env.pop(key, None)
    log = out / (arm + ".log")
    with log.open("xb") as stream:
        subprocess.run([project / "build/game.exe"], cwd=project, env=env,
                       stdout=stream, stderr=subprocess.STDOUT, check=True)
    rows = [json.loads(line.split(b"GI_PEAK ", 1)[1])
            for line in log.read_bytes().splitlines() if b"GI_PEAK " in line]
    assert rows and all(r["Seq"] == i and not r["Invalid"] for i, r in enumerate(rows, 1))
    last = rows[-1]
    assert last["Allocations"] == last["Frees"] > 0
    assert last["CPU"] == last["GPU"] == last["Retiring"] == 0
    assert last["PeakGPU"] == max(r["GPU"] for r in rows)
    samples = [r for r in rows if r["Event"] == "prepare"]
    for r in samples:
        s = r["Sample"]
        assert s["Estimate"] == max(r["CPU"], s["StartCPU"] + s["Incoming"] +
                                    s["GrossAlloc"]) + s["IntervalGPU"]
    peak = max(samples, key=lambda r: r["Sample"]["Estimate"])
    assert last["PeakEstimate"] == peak["Sample"]["Estimate"]
    for r in samples:
        if r["Sample"]["Rebuild"] or not r["Sample"]["Ready"]:
            print(arm, "transition", r)
    print(arm, "peak", peak, "last", last)
'@ | python -B - $project
```

The [bench harness](../../../../tools/gi-production/gameplay/bench.go) makes each process close automatically. Ignore its CSV timings. Keep the build hashes, launch parameters, complete log, actual raster, platform and device identity. The [ordinary partition](../../../../tools/gi-production/gameplay/door.go) alternates between two authored poses. The [pressure option](../../../../tools/gi-production/gameplay/pressure.go) uses the same lift and applies factors 1, 0, 0.25, 0.5 and 0 on consecutive component updates starting at 40. [Surface settings](../../../../tools/gi-production/gameplay/surface.go) disable at the 100-frame callback and re-enable at 120. Check actual rebuilds, restore flags, queue overlap and the intermediate drain. A component update and a renderer preparation can have different indices. Do not infer an unseen pose from a scheduled callback.

The Android renderer emits the same `GI_PEAK ` lines via `KaijuEngineLog` when the ARM64 library is compiled with the additional `gipeak` tag. Preserve the full log through device teardown. The normal [Android builder](../../../../tools/gi-production/android/build.py) and session controls do not select this tag or set the pressure environment variable. Confirm actual support before claiming a phone pressure trial. An off-only view bypasses preparation. Collect external process counters in both arms separately.

## Interpreting the records

- `Seq` counts emitted events. `Prepare` counts calls across views. Events cover each new estimate peak, new allocation batch, rebuild, release, tracked free, failed or disabled preparation and every 60th call. `Invalid` stays true after a failed active preparation, unsupported overlap, duplicate allocation, inconsistent requirement or capacity error. The ledger can track 16 views and 256 live memory allocations. The snapshot scan rejects more than 4,096 placements. Treat a gap, truncated teardown or invalid trial as unverified.
- `CPU` sums per-view logical bytes, the surface state, snapshot object capacity, GI UVs, unused corner capacity and distinct referenced base, ORM and emissive ray tiles. The field's charge already includes its cached prior solution when retained. Within one view a new snapshot excludes mesh and tile storage shared with its predecessor from `Incoming`. Separate views can conservatively charge shared inputs more than once.
- `GPU` sums `vkGetBufferMemoryRequirements.Size` for each successful surface vertex/index or storage block. This equals the requested [Vulkan allocation size](../../../../src/rendering/gpu_device_vulkan.go). Mapped host pointers refer to those same bytes. `Retiring` is the subset queued for delayed release. The [fence queue](../../../../src/rendering/vk_buffer_destroyer.go) clears the original Go block on retirement. The diagnostic removes its device and memory identity only after `vkFreeMemory`. The counts span all views. `PeakGPU` records the largest simultaneous tracked allocation.
- `GrossAlloc` is the process-wide increase in Go `TotalAlloc` inside one preparation. It includes discarded arrays, workers, unrelated concurrent Go allocations and any instrumentation executed in that interval. The estimate charges starting logical CPU bytes, new inputs and gross allocation, or the final logical CPU total if larger. It then adds the interval's maximum GPU charge. This avoids counting a newly constructed field twice. `PeakEstimate` is the largest such sample. `HeapBefore/After`, `StackBefore/After` and `Collections` give context for process activity and collection between samples.
- This is a stress estimate for the tracked work. It cannot bound physical residency, allocator slack, unreclaimed prior generations, all render inputs outside the snapshot, stack peaks, unrelated scene capture, driver internals, shader pipelines, descriptors or platform graphics overhead. Compare with external memory observations separately. A small estimate alone cannot establish the [32 MB / 128 MB budgets](../BUDGET.md). See the [earlier packed-field scenarios](packed.md) for the original uncertainty.

## Host verification

From `src` the following passed on Windows with the existing Go cache. They cover handle reuse on two devices, fence overlap and drain, ledger overflow, retained versus gross costs, snapshot sharing, JSON output and normal untagged lifetime behavior. All allocation records in the unit tests use simulated handles.

```powershell
go test -tags gipeak,uniformmaps,surfacegi -count=3 -run '^TestSurfaceGI(Peak|PublicationLifetime|LatticeRetrySpans|OriginalFaceIndices)' ./rendering
go test -count=3 -run '^TestSurfaceGI(PublicationLifetime|LatticeRetrySpans|OriginalFaceIndices)$' ./rendering
```

## R6 desktop pressure comparison

**The tracked pressure estimate fell by 3,813,274 bytes, from 32,222,132 to 28,408,858.** That leaves 3,591,142 bytes against the 32,000,000-byte phone target or 99,591,142 against the desktop target, before the omissions above. These are Windows estimates on an RTX 4080 SUPER at a 1280 × 720 window and raster. No Surface Duo 2 peak or physical working-set limit follows from them.

The [renderer](../../../../src/rendering/surface_gi_vulkan.go) now hands off the previous immutable vertex and index block after a successful rebuild. It checks the ready state, unchanged settings, ordered mesh identities, weak corner identities, material inputs, scales, face and site counts, per-face levels and draw ranges. No vertex or index writes occur during handoff. The renderer recreates the publication slots and draw coverage. It keeps the existing two-solution CPU policy. `Reuses` counts geometry handoffs, independently of `Restored` for a cached CPU solution. The additional identities and state raised the sampled single-pose CPU charge by 208 bytes.

I implemented this change and recomputed the measurements from the coordinator's six logs in `.cache/gi-peak` and `.cache/gi-peak-reuse`. The control and handoff used the R6 Gallery in `.cache/gi-r6`. The [code above](#desktop-reproduction) checks the current build. For the recorded comparison the coordinator used separate executables beside the same game.dat. The handoff's `.cache/gi-reuse.json` overlay replaced only `surface_gi_vulkan.go`, `surface_gi_peak.go` and `surface_gi_peak_disabled.go` in the exported renderer. I verified the following files on disk. The event stream alone cannot authenticate a binary.

| File | SHA-256 |
|---|---|
| Control peak.exe | `371891621ea0e675c8754204d232f4157128b6262516485d81328b022f0824ca` |
| Handoff reusepeak.exe | `8b9ebbb54723dca898ec5a9bc03659134b0d6d4f778a62f6215c333590965c51` |
| game.dat | `e9cb9e5a9085ac63857236112f1d8cc57a2752d7beb584ddf7aadd009ff71cf7` |
| Control pressure.log | `c22325d8520d489169f728465ff81db390cb1c44f86b7665becb9fc6f03afcc6` |
| Handoff pressure.log | `c53e646f4ea8379888228fa3a86a43de96ee84bfeebbb75deea8fad5e7ce99c5` |

One process ran each arm and route. All used shared illumination, 16 orders and 6,228 sites. Each allocation count below matched actual frees. GPU bytes at the largest combined estimate and the largest simultaneous GPU charge can occur on different preparations.

| Route | Arm | Estimate B | Prepare | GPU then B | GPU peak B | Allocations | Handoffs |
|---|---|---:|---:|---:|---:|---:|---:|
| Tour | Control | 11,327,464 | 1 | 847,744 | 997,248 | 4 | 0 |
| Tour | Handoff | 11,328,784 | 1 | 847,744 | 997,248 | 4 | 0 |
| Door | Control | 20,721,934 | 41 | 1,844,992 | 1,994,496 | 20 | 0 |
| Door | Handoff | 19,954,678 | 41 | 1,072,000 | 1,221,504 | 16 | 4 |
| Pressure | Control | 32,222,132 | 45 | 5,235,968 | 5,385,472 | 20 | 0 |
| Pressure | Handoff | 28,408,858 | 43 | 1,221,504 | 1,520,512 | 15 | 5 |

### Pressure trace

| Prepare | Donors | CPU restored | Control estimate B | Handoff estimate B | Handoff GPU B | Of which retiring B |
|---:|---:|---|---:|---:|---:|---:|
| 1 | 10,048 | No | 11,343,304 | 11,326,904 | 847,744 | 0 |
| 41 | 10,616 | No | 20,724,294 | 19,961,542 | 1,072,000 | 224,256 |
| 42 | 10,048 | Yes | 19,289,994 | 17,743,634 | 1,146,752 | 299,008 |
| 43 | 11,949 | No | 30,727,266 | 28,408,858 | 1,221,504 | 373,760 |
| 44 | 10,491 | No | 31,395,020 | 28,311,340 | 1,296,256 | 448,512 |
| 45 | 10,048 | No | 32,222,132 | 28,361,004 | 1,371,008 | 523,264 |
| 102 | 10,048 | No | 11,315,624 | 11,334,664 | 847,744 | 0 |

The old maximum sums 16,640,900 starting CPU bytes, 3,048 incoming bytes, 10,342,216 gross allocated bytes and 5,235,968 simultaneous GPU bytes. The new maximum sums 16,388,898, 3,048, 10,795,408 and 1,221,504. Both GPU maxima occurred at prepare 47. The GPU difference of 3,864,960 bytes equals five avoided 772,992-byte geometry blocks. Each transition still allocated a fresh 74,752-byte publication slot. Both pressure runs drained at prepare 101 and again at teardown after 149 preparations. Tour and ordinary door each completed 168 preparations. All 181 event sequence numbers were contiguous within their processes. No invalid flags were set. All final CPU, GPU and retiring counts were zero.

The [handoff tests](../../../../src/rendering/surface_gi_reuse_test.go) check an in-flight sentinel against rewrites, blackout and fresh publication, incompatible settings, scale and mesh changes, a replaced corner slice, invalidation, failed rebuild and retry, and one deferred retirement per allocation. The tagged ledger also rejects reuse after retirement. Both commands passed three repetitions from `src`.

```powershell
go test -count=3 -run '^TestSurfaceGI' ./rendering
go test -tags gipeak,uniformmaps,surfacegi -count=3 -run '^TestSurfaceGI' ./rendering
```

This is a measured reduction on one fixed workload. The tour estimate rose by 1,320 bytes. Gross allocation includes other Go work, so a single pair cannot resolve that small change. The pressure route covers two unseen lifts and a return beyond the cache. Different geometry, levels, material reloads or concurrent views can still require full replacement. Matched image checks, actual gameplay timing and a phone memory trial require separate evidence.

## Later phone measurements

The [R7 Duo 2 replay](duo-motion.md) and [original-triangle replay](triangle-duo.md) use separate diagnostic APKs. Driver allocations, allocator overhead and untracked transients are still outside the estimate.
