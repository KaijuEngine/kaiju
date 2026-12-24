# Independent Duo 2 check of uniform material maps

**The isolated cook passed the idle repeat test and short moving timing screen. Stationary cost missed by 0.965 ms.** Pixel repeatability applies to one Gallery pose on Surface Duo 2. Moving image quality, convergence, sustained performance, lighting accuracy, editor round trips and the shipping renderer require separate evidence.

## Saved evidence

I independently parsed `.cache/gi-flat-phone-pixels.json` and `.cache/gi-flat-phone-pixels.log` from the dd381ee5d replay. The session version was `session-temporal16-2c1ea1c4fb994bbc9b1403f0ebdcfaf8`. The coordinator ran the phone. I reviewed files only.

| File | SHA-256 |
| --- | --- |
| Pixel JSON | `c9fcdb987c2d90b84d1e5b885b5d227a09dd44e19b947a7c82679096763053e7` |
| Delta log | `3553f4012b753aa27bf655e9a8b4f85cfc26be95250a94ccb3864140aa743568` |
| APK | `f60398e32cf2b234734496e929f11953bcf57326fe8759d38127d1687a579e35` |
| game.dat | `5249eb0b107cca19d112cc5651a5e99ab58f19407f2cdb18c62a39a0c247a4a4` |

I verified the APK and both embedded and local game.dat against the pixel and timing manifests. The [mobile archive](resume-mobile.zip) contains the two pixel records, the coordinator's short run log and the short directory including the rejected log. SHA-256 is `f83b0d1231f3c85902dd22b98dbe2c3c72afc4578f1d45a1336aadcb001799d2`. All 115 entries passed CRC and source comparison. I stripped three lines before the session marker in each of the 37 device logs, including a local source path in the unrelated toggle key warning for issue 494. All subsequent lines are unchanged. The archive contains no APK, panel capture, device serial or local path.

Each of four process launches has 12 renderer RGB hashes at ticks 60 through 69, 90 and 120, plus three later 1280 × 720 application crops from Android. All 44 deltas against each launch's tick 60 have the expected arm and tick, a single distinct token per launch, zero changed pixels, peak zero and empty bounds (1280,720,−1,−1). All 48 renderer and 12 display hashes match the corresponding entries below. Compare within each column because the renderer reads the preceding composite while the screen samples follow Android composition.

| Arms | Renderer SHA-256 | Display SHA-256 |
| --- | --- | --- |
| Off and repeat off | `2089838d3bc735add77d81922adce8310c18e7fcac53df22de98b55718e509e4` | `145a84b8e9f0aca210eb84448beeac7ac29160487a81f6a1ab0f1f600b2e3906` |
| Updating and frozen | `893578f35f8bbbe66ea612144479e2eca52554ab9644574b9d8c418c8208c918` | `81af5b4a6fec734a6cb3dca01fc1faeb5a8ef63299d6833dfb86c76c01d81d30` |

The recorded display comparison against off found 895,806 changed pixels, 895,699 above one code and peak absolute channel change 115 for both lit arms. The bounds span the frame. Raw buffers and full launch logs are absent, so I could check equality independently from the digests and inspect the capture code but could not recompute that histogram, judge the sign of the response or inspect visual quality.

Both off arms match every saved disabled renderer and display sample in [white](white-pixels.json) and [decay16](decay16-pixels.json). Their lit images differ from this adaptive receiver. Against the two [unstable controls](resume-verification.md#surface-duo-2-idle-replay), the number of individual samples that match this new result is as follows. Each denominator combines two arms.

| Earlier cook | Off renderer / 24 | Off display / 6 | Lit renderer / 24 | Lit display / 6 |
| --- | ---: | ---: | ---: | ---: |
| R1 | 3 | 0 | 14 | 2 |
| Explicit gradients | 6 | 0 | 20 | 5 |

The new stable lit result already appeared intermittently in the failed controls. None of the earlier disabled screen crops from those two tests matched. Equality with an arbitrary single R1 sample would be an unreliable criterion.

## Arm and content checks

The [session](../../../../tools/gi-production/gameplay/session_android.go) and [solver](../../../../tools/gi-production/gameplay/surface.go) select six subdivisions, fixed-step idle play and the temporal16 adaptive receiver. Both enabled modes use 168 refined area directions, 16 orders, opening guidance and compact 0.35 m donors. Shared enables temporal propagation. Lookup freezes the solution with temporal propagation disabled. Off skips GI inputs and disables the lattice. The [paired reader](../../../../tools/gi-production/android/receiver_pixels.py) checks the session, build, raster, no fallback, zero skipped faces, 276 faces, 6,228 sites, one light and positive donors for the lit captures. It allows one or two updates in shared, one in lookup and zero faces, sites and updates in off. The saved JSON retains the hashes and receiver identity. The detailed state checks rely on the live runner.

The five editable Studio graphs, map references, Stage, OBJ, Stone PNG and all 20 files under `src` in `.cache/gi-flat` agree with `.cache/gi-r2`. Only the compiled `Program` field changed in each material. R1 and the gradient test have different generated asset IDs and mesh and material table order. Resolving those tables per entity, replacing asset UUIDs with relative content paths and entity UUIDs with unique names gives identical fields for all 25 entities and all five material documents excluding `Program` in all four cooks. This includes the lamp, camera and Limestone's Stone binding. Both older phone attempts used the R1 SDK, so the change in repeatability alone cannot isolate the cause.

All five compiled fragment modules have SHA-256 `d0c6bb4f756aeb3dd5051f50ef868d135462bfd45bfdac770ffe3d25a7e809e5`. Each reflects a 16-byte unsigned vector followed by a four-byte mask in the fragment stage only. I checked the Plaster SPIR-V directly. It reads the mask and color indices 0, 1, 3 and 2, adds four unpack operations and retains six implicit sample instructions. The declared slots in all five materials are base, emission, normal and ORM. In the checkout, the three 64 × 64 default PNGs decode to opaque white, transparent black and (128,128,255,255). The 128 × 128 Stone image spans 134–231 in each RGB channel and must continue through the descriptor. These static checks cannot confirm which mask bits the GPU received.

## Short timing replay

Surface Duo 2, Android 12, Adreno 660, 1280 × 720 window and raster. GPU timestamps have 48 valid bits and a 52.083332 ns period. The [benchmark](../../../../tools/gi-production/gameplay/bench.go) schedules 32 warm frames, drops the first GPU timestamp sample and records 120 host update intervals and corresponding submitted GPU durations. Each trial mirrors three modes, reversing the starting order on the middle trial. I paired equal ticks in matching halves of each trial and took the nearest rank of the 720 paired differences per route and mode. These are host milliseconds, including waits.

| Route and mode | Absolute mean | Mean over off | Paired P95 | Trial means over off |
| --- | ---: | ---: | ---: | --- |
| Tour off | 29.885128 | — | — | — |
| Tour frozen | 31.093013 | 1.207885 | 2.533177 | 0.101289, 1.709667, 1.812698 |
| Tour updating | 30.712614 | 0.827486 | 2.481614 | −1.007384, 1.705845, 1.783997 |
| Idle off | 28.062485 | — | — | — |
| Idle frozen | 29.372164 | 1.309679 | 2.532604 | 1.807311, 0.313237, 1.808488 |
| Idle updating | 29.327274 | 1.264790 | 2.530989 | 1.808648, 0.137815, 1.847905 |

I independently reconciled all 36 distinct accepted launches, 4,320 rows and GPU pass sums with their logs and every field in the timing summary. All accepted blocks had ticks 34–153 and sequences 33–152, zero dropped timestamps and no invalid or readback markers. Each pass reported 120 opaque, combine and blit calls and zero shadow updates or dispatches. The initial tour trial 0 slot 5 off log has 119 rows, missing tick 42 despite its completion marker. Only the complete replacement block contributes. Replaying the [pass reader](../../../../tools/gi-production/android/passes.py) and [timing reader](../../../../tools/gi-production/measure.py) against the sanitized archive also reproduced both summaries exactly.

The tour averaged 32.56 updating intervals/s with zero updating intervals above 33⅓ ms, versus 76 such intervals in off. The first off block averaged 34.535 ms. GPU combine there cost 16.795 ms versus 14.209 in the mirrored off block. The first frozen block also had a high combine time of 15.096 ms. Idle trial 1 slot 2 off averaged 30.764 ms and combine cost 15.644 ms versus 14.181 ms in the next off block. These shifts in common passes depress the measured increments. The logs contain no clock or temperature records to establish the cause.

As a sensitivity check only, tour trials 1 and 2 give +1.745 ms updating mean and +2.527 ms paired P95. Idle trials 0 and 2 give +1.828 ms updating mean and +1.808 ms frozen. The table retains all accepted trials. The [short screen](../ACCEPTANCE.md) verdict is unchanged in both calculations.

Across all blocks the updating tour added 9.484 ms of recording time while present time fell by 8.277 ms. These overlap other work and cannot be treated as free CPU capacity. Idle added 1.492 ms in opaque and saved 0.226 ms in combine. Frozen idle added 1.526 ms in opaque. Reducing only propagation work cannot resolve the stationary miss. At tick 60 every updating tour reported 60 updates, feedback age 59, 10,048 donors and 74,736 uploaded bytes. Updating idle reported one update, age zero and zero upload. Both reported 8,600,888 CPU bytes and 1,146,752 GPU bytes. These are snapshots excluding scratch, full resource peaks and displaced costs. Short intervals cannot determine endurance or actual displayed cadence.

## Risks in the isolated cook

- The experimental SDK infers eligibility from the GI flags and the fragment block ending at byte 20. An unrelated block could satisfy that test. The writer passes the pipeline's configured byte count from a five-word buffer, while pipeline validation permits larger ranges. The Gallery's basic pipeline starts without a push range and the experiment adds exactly 20 bytes. Require an explicit compiler opt-in, a verified layout and a bounded write before reuse.
- The upload scan accepts full uniform single-layer RGBA8 UNORM and restricts sRGB RGB channels to endpoints. It clears eligibility on queued writes and replacement. Exercise a one-texel change, reload back to uniform, texture rebinding between draws and upload cancellation with frames in flight. Check previously ineligible maps, explicit LOD, custom graphs and alternate passes independently. No such edits occur during this idle test.
- This per-draw branch still reserves the descriptors and original textures. Account for scanning, push traffic and any alternate shader modules. Matching the old off image here does not establish unchanged cost. Rerun the paired test after integrating any changes to module selection or texture lifetime.

## Separate runtime integration

I reviewed the later optional [Studio build](../../../../src/rendering/materialbuild/build.go), [Vulkan selection](../../../../src/rendering/material_program.go) and [layout checks](../../../../src/rendering/material_uniform.go) in source. This path keeps the ordinary surface and adds an alternate for eligible rigid stock PBR. The alternate preserves the portable property metadata and responses. It checks the shared vertex, sampler order, instance and buffer layouts, absence of competing push ranges and exact fragment block shape. The draw writes exactly 20 bytes. This addresses the inference and size risks in the isolated cook. Missing or unready textures leave their mask bits clear. Replacement, queued writes and render-target blits clear eligibility.

The initial thumbnail path renamed only the portable surface, conflicting with the alternate name check. I verified the correction in [thumbnail generation](../../../../src/editor/project/project_database/content_previews/material_content_preview.go). It copies the program and alternate and renames both. [Material profiling](../../../../src/editor/authoring/material_profile.go) now includes the additional module. This is a source review. The measurements above belong exclusively to the isolated APK.

One load-order dependency remains. The `uniformmaps` build tag enables scanning at device setup. An untagged Vulkan player loading a dual program enables scanning upon the first eligible material load. Preloaded textures may therefore continue sampling normally until re-upload. Compare cold and preloaded defaults, including the phone launch sequence, and verify the tagged runtime with the exact Studio cook before treating the isolated result as transferable.

## Repeat the checks

For a matching installed diagnostic build, set `AFTERLIGHT_SIDE_BY_SIDE=1` and use `python receiver_pixels.py --serial DEVICE --apk APK --receiver temporal16 --paired` from [the Android tools](../../../../tools/gi-production/android/). Preserve stdout and stderr separately. Whenever feasible retain the token-matched session, view, build and pixel records for independent state checks. Keep image readbacks outside every timing arm.

For offline replay from the repository root, choose a fresh extraction directory. The following verifies the logs, timing CSVs, pass totals and summaries with the repository readers.

```powershell
Expand-Archive docs/research/gi/p1/resume-mobile.zip .cache/gi-flat-replay
@'
import json, sys
from pathlib import Path
sys.path.insert(0, "tools/gi-production/android")
import passes, measure
folder = Path(".cache/gi-flat-replay/short")
assert passes.summarize(folder) == json.loads((folder / "passes.json").read_text())
measure.MODES = ("off", "lookup", "shared")
stats = {r: measure.measure(folder, r, True) for r in ("tour", "idle")}
assert stats == json.loads((folder / "summary.json").read_text())
'@ | python -B -
```
