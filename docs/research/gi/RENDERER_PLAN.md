# Milestone 6 renderer plan

[CURRENT](CURRENT.md) governs authorization. This plan does not lift a
stop. It covers the [Radeon objective](ACCEPTANCE.md#intermediate-radeon-renderer-objective)
within the [approved roadmap](ROADMAP.md#milestone-6). Keep shader tuning
parked. Focus on reliable rendering, then reduce the cost of producing
each frame. Keep benchmark behavior in the game project.

## Decision for the next run

**Recommended after approval.** Find where two supposedly identical
frames first diverge. Compare #19 DepthSun with #26 DepthXYZ using
the same shaders. In parallel, identify which opaque work can be
eliminated safely. A faster visibility pass alone cannot reach 60 FPS.

**Alternative if the owner keeps artifact diagnosis parked.** Keep #19
as the only reference and investigate unused attachment writes and
composition first. Leave #26 rejected. On either path preserve the
original scene and reject unexplained visual changes.

## Evidence and frame budget

The [#26 comparison](DUO_RENDERER.md#26-timing-evidence-and-27-gate)
measured **39.055 ms per frame** on #19 across two runs. Reaching 60 FPS
requires saving about **22.39 ms**. Main GPU time alone was 29.576 ms.
The [queue trace](DUO_RENDERER.md#critical-path-trace-2337-utc) found
6.210–7.222 ms of auxiliary visibility work in two diagnostic runs.
CPU recording includes a fence wait for GPU work. Adding those times
would double count work. Seven texture setup frames had large stalls.
The final 360 frames had no such setups and still missed the target.

Use this **provisional allocation** to judge the scale of each proposal.
The figures are planning estimates. Rebalance them from a common queue
timeline as evidence improves. Only measured whole-game performance
and the existing quality checks determine success.

| Critical path work | Proposed ms | What to establish |
| --- | ---: | --- |
| Visibility outside the main GPU span | 2.50 | Cost of depth fill and queries separately |
| Opaque, including its prepass | 7.50 | Repeated geometry, shading, attachment traffic |
| Shadows | 2.30 | Cost per cascade and per updated region |
| Composition | 2.10 | Required position, normal and color reads |
| Transparency and final blit | 0.90 | Required formats, copies and presentation path |
| Remaining gaps between GPU submissions | 1.36 | Uncovered CPU, uploads and scheduling delays |
| **Total** | **16.66** | **60 FPS at native 1920×1080** |

Report the opening 96 frames and the 360 edit frames separately alongside
the full 456. Use adjacent GPU timestamps on one queue clock to explain
wall time. Distinguish measured bytes from estimates based on formats.
Keep instrumented traces separate from uncaptured performance runs.

## Coordinated work after authorization

One lead owns the attempt ledger, hardware schedule and integration.
Parallelize independent reviews and nonconflicting changes. Serialize
competing benchmarks and keep one mechanism per comparison. Rank proposals
by recoverable whole-frame milliseconds, evidence and correctness risk.

| Workstream | First deliverable |
| --- | --- |
| Renderer correctness and synchronization | Trace per-draw mesh, instance, descriptor and image generations through uploads, queue submission, fence completion, reuse and eviction. Check visibility decisions as well as counts. |
| CPU and GPU timeline | Map the two visibility phases, waits, setup spikes, main passes and present on the same frames. Identify waits with no independent work available to overlap. |
| Geometry and visibility | Count repeated draws, triangles and vertex bytes. Check immutable XYZ data and in-place invalidation. Private visibility depth and biased main depth use different coverage and comparisons. |
| Opaque and composition | Inventory consumers of each attachment, including other views, debug, post, temporal and readback. Estimate the benefit of skipping unused writes and preserve the full path whenever uncertain. See the [pass review](RADEON_PASS_REVIEW.md). |
| Shadows | Separate opening camera motion from edit-driven updates. Quantify redundant caster work without changing cascade coverage, filtering or update response. |
| Dedicated mobile review | Use the [Duo evidence](MOBILE_STALL_REVIEW.md) to rank phone-specific costs and check memory and synchronization implications. Keep the phone idle during desktop-only work. Retain the memory guard, watchdog, battery limits, ADB access and restoration procedure for authorized device runs. |
| Independent verification | Reproduce controls, check actual path selection, compare decoded motion and timings, and challenge any claimed gain. |

### First diagnostic comparison

1. Confirm control hashes and a clean repeated #19 baseline. Use fresh
   output directories. If #19 varies, investigate the control first.
2. For #26, compare the same indexed poses across repetitions. Include
   indices 24 and 48 and their neighbors, but retain the full route.
   Capture opaque HDR color and alpha, depth and occupancy before
   composition alongside final color. Correlate differences with the
   recorded resource identities, visibility and completion order.
3. Separate missing coverage, occupied surfaces with wrong color, and
   loss after composition. If instrumentation suppresses the error,
   report the uncertainty. Matching draw totals alone cannot establish
   identical geometry or resources. Choose a change only after identifying
   a testable cause and its expected image and timing effects.

## Reproduce the control

Use the current local tree including uncommitted documentation and
overlays. Keep binaries, project assets, scratch data and private files
out of Git. Preserve the verified player and adjacent archive under
`D:\KaijuSCGI-Scratch-261226-1615\accounting\build`.

| File | SHA-256 |
| --- | --- |
| `DepthSun.exe` | `4519d638f3a056b5171ed68454cd5ddca16474267305182c548bd5931409b83b` |
| `game.dat` | `e361e81b1531d56388a574ff32efb08353d4c4c9dfb9b85072a5cc17bee10685` |

From the repository root, these PowerShell commands read saved reports
without launching a player. The first comparison pairs the original
control with a rejected candidate. The second checks the traced pair
before interpreting its queue spans.

```powershell
$w = 'D:\KaijuSCGI-Scratch-261226-1615\rad13'
python -B tools/scgi-quality/radeon_intervals.py "$w/off-measure-DepthSun11" "$w/off-measure-DepthXYZ1" "$w/off-measure-DepthSun12" "$w/off-measure-DepthXYZ2"
python -B tools/scgi-quality/radeon_intervals.py "$w/off-measure-DepthVisBase3" "$w/off-measure-DepthVisPacked1"
python -B tools/scgi-quality/radeon_queue_report.py "$w/off-measure-DepthVisBase3" "$w/off-measure-DepthVisPacked1"
```

Keep `rad13/DepthSun/overlay.json`, `off-capture-DepthSun`, repeats
`off-capture-DepthSun6` and `off-capture-DepthSun9`, and
`on-capture-DepthSun`. Exclude interrupted Sun8 capture. For launch
settings see `.cache/scgi/renderer8/radeon/xyz26.ps1` and the
[experiment log](DUO_RENDERER.md). Use new run names. Verify
`go env GOCACHE` remains `R:\Temp\gocache` and use `go clean -cache`
when full. Do not copy obsolete cache overrides from older controllers.

## Verification and exit

- Recover the saved-project validator and check `.cache/scgi/QualityShared`
  before game work. Follow [authoring requirements](../../../AGENTS.md#mandatory-authoring-requirements)
  through the final save. Keep existing editable materials and Stage objects.
- Use the 702-model Shared red route, 48 warmup frames and 456 measured
  frames. Hold camera, edits, textures, lighting, shadows, exposure,
  raster and output constant. Check GI-off counters, timestamp coverage
  and actual GPU. Reduced diagnostics cannot qualify.
- Compare two full motion replays to the reference using indexed raw
  hashes and decoded mismatches. Preserve failures even if a repeat
  passes. Time separately in control–candidate–candidate–control order.
  Report mean, median, p95, p99, budget hits, memory and limitations.
- Require independent motion and timing checks before keeping a gain.
  Verify paired Low and all affected presets and devices per the
  [roadmap](ROADMAP.md#milestone-6). Keep unverified results explicit.
  Retain [patch accounting](PATCH_ACCOUNTING.md) for subsequent GI work.
- Apply the [stop rule](RESEARCH_PROTOCOL.md#recover-from-a-failed-check)
  across all agents. At three distinct attempts on the same unresolved
  problem or one hour without progress, whichever comes first, stop
  all work, preserve the control, report evidence and alternatives,
  and wait for the owner. Update [CURRENT](CURRENT.md) using the
  [handoff procedure](CONTINUATION.md).
