# Independent Gallery partition replay

**[Final build](#final-build) matches GI off on every sealed frame. The first lift still adds 203 ms on average.** Returning to either previously solved pose is much cheaper. This two-position test fails the desktop mean budget and leaves continuous motion unqualified. The initial build below stalled for over half a second.

## What changed on screen

The [partition component](../../../../tools/gi-production/gameplay/door.go) raises the wall by 10 units in one update, then lowers it 40 updates later. The [door route](../../../../tools/gi-production/gameplay/tour.go) holds the camera and lamp fixed. The [motion clip](door-motion.mp4) plays 151 samples at 30 per second. Its normalized playback hides the pause.

I grouped all 604 original PNGs by SHA-256, decoded the ten distinct files and compared RGB bytes at matching coordinates. Each of the four 1280 × 720 streams contains 010–160 inclusive. The streams were off, shared, shared-indirect and a second shared run. [Readback](../../../../tools/gi-production/gameplay/capture.go) samples the preceding submitted image before the next update. These are separate untimed runs.

| PNGs | Partition | Indirect-only pixels above zero per frame | Combined shared versus off |
|---|---|---:|---|
| 010–040, 081–120 | Sealed | 0 | 17 pixels differ by more than one code |
| 041–080, 121–160 | Open | 910,445 | 910,142 changed, 910,140 by more than one code |

Each stream changed state at 041, 081 and 121. The first restored images at 081 and 121 were byte-identical to 010 and 041 respectively. All 65,433,600 sealed indirect pixel observations were black. The bright diagonal seam near the floor is visible with GI disabled too. In sealed frame 010, 313 combined pixels changed, with the largest channel difference of 115 at (441,479), from (170,196,215) to (83,92,100). The combined render still needs edge investigation. Black indirect output alone cannot establish exact renderer parity or bound sub-code leakage.

The interior of the matte box, x ∈ [550,730), y ∈ [460,600), stayed aligned in all states. Its 25,200 pixels were unchanged with the partition sealed and all changed when opened. Mean display RGB was (110.05,114.72,114.76) for off in either pose and shared when sealed, (174.63,156.56,147.37) for shared when open and (138.55,98.03,78.07) for open indirect-only. A dark foot under the bench at [86,132) × [513,537) stayed black in open indirect-only. Two pixels there differed by one code in the open combined comparison. Measuring linear energy would require a separate control.

Held frames were not perfectly repeatable. Compared with each stream's first matching pose, variants differed by one code at 12 pixels in sealed off, 18 in sealed shared, 15 in open indirect-only and 8 in open replay shared. None of these variants changed the matte control.

## Cost of a new pose

I checked all six CSVs and seven logs in [door-replay.zip](door-replay.zip) against the original files. Each timing run contains 120 consecutive records at ticks 34–153 and sequences 33–152, zero reported drops, positive GPU and opaque durations, and a sum of frame intervals matching its elapsed time header. All report 1280 × 720 output and raster on an RTX 4070. Pair shared minus off by tick within runs 1−0, 2−3 and 5−4. Statistics use all 360 samples per row with nearest-rank upper percentiles, in milliseconds.

| Frame interval | Mean | Median | P95 | P99 | Maximum |
|---|---:|---:|---:|---:|---:|
| Off | 0.983614 | 0.99670 | 1.3358 | 1.4832 | 1.6409 |
| Shared | 5.739810 | 1.05695 | 1.7176 | 2.4128 | 570.3368 |
| Paired increment | 4.756196 | 0.08125 | 0.798499 | 1.2692 | 568.9075 |

Trial mean increments were 4.796663, 4.855928 and 4.615996 ms. Only 3 of 360 intervals contain the first lift, so even P99 misses every stall.

| Event | Interval tick | Shared intervals in run order (ms) | Mean increment (ms) |
|---|---:|---|---:|
| First lift | 43 | 565.7318, 570.3368, 543.7280 | 558.524867 |
| Return closed | 83 | 2.2594, 2.3706, 2.0814 | 0.907300 |
| Return open | 123 | 2.4128, 2.2586, 2.0864 | 1.032467 |

The largest shared recording costs were 564.5254, 568.4146 and 542.5253 ms at tick 42. GPU durations at 43 were 1.04–1.07 ms. The overall paired GPU mean increment was 0.173558 ms. The evidence points to synchronous host preparation. Recording timestamps, game intervals and capture indices run on different schedules. These offsets do not measure input-to-display latency. Removing only the three first-lift intervals gives a diagnostic +0.102677 ms mean. They remain in the verdict.

## Reuse and limits

The [renderer](../../../../src/rendering/surface_gi_vulkan.go) can retain one previous CPU solution when the materials match and the accounted total fits 20,000,000 bytes. Returning requires matching geometry and donor keys. The replay reports 276 triangles, 6,228 sites, one light, 16 orders, 10,048 sealed donors and 10,616 open donors. Reported CPU storage rises from 8,581,840 to 17,571,188 bytes, then 17,571,228 on return. The first opening shows no restore. Later close and reopen samples report restoration and fresh uploads. The flag describes the solution and cannot count per-frame hits. The reported storage excludes other process costs.

To repeat with the [authored door configuration](door-authoring.json), run `python tools/gi-production/desktop.py shared --project .cache/gi-door16 --route door --receiver adaptive --sampler orders16` from the root. Set `AFTERLIGHT_CAPTURE` to a distinct directory per mode, substitute `off` and `shared-indirect` as needed and replay shared once more. For timing, clear capture and set `AFTERLIGHT_MEASURE` to a fresh CSV path per run in the order off, shared, shared, off, off, shared. The archived logs and CSVs allow timing reanalysis. The video is lossy and cannot reproduce exact pixel tests.

This exercises an exact return to two poses under fixed lighting. New intermediate positions, deformation, eviction, moving lights, sustained costs and mobile presentation need separate evidence. See also the [CPU dynamic checks](dynamic-verification.md).

## Follow-up coverage replay

I grouped the 302 new `gi-door-zero` PNGs by hash and compared every distinct 1280 × 720 off/shared pair with the same controls. This separate untimed build changed the sealed result. All 71 sealed frames in each stream were identical within that stream. The off image matched original 010. The shared image changed at 250 pixels relative to the original shared 010, including 16 by more than one code.

| Sealed comparison | Changed pixels | Above one code | Largest channel delta |
|---|---:|---:|---:|
| Original 010 off versus shared | 313 | 17 | 115 |
| Follow-up off versus shared, every sealed frame | 64 | 2 | 108 |

The residual large differences have opposite signs along the diagonal seam. At (464,455) the pixel changed from (170,196,215) to (101,106,107). At (395,527) it changed from (100,106,107) to (170,196,215). Neither falls inside the matte or bench controls.

Open shared frames match the original shared 041 exactly. Off has two open variants differing from original 041 by one code at 15 or 16 pixels. All open pairs still have 910,142 changed pixels, 910,140 above one code and peak 89. The same 25,200 matte pixels respond. Shared logs still show 16 orders and both restored poses. This pair did not repeat indirect-only or timing checks.

### Per-face replay

The [next correction](../../../../src/rendering/surface_gi_lattice.go) draws a fully dark face with its original three corners even when the mesh has other lit faces. I compared all 151 `gi-door-face/shared` frames against the preceding `gi-door-zero/off` control. **All 71 sealed frames now match off pixel for pixel**, including both residual seam coordinates. This comparison uses the previous off executable and a new shared executable.

Open shared 041–080 and 121–136 match the original shared 041. Open shared 137–160 change eight pixels by one code relative to that reference. All 80 open comparisons against off retain the same changed pixel counts and peak as above, without changing the matte or bench control response. The log shows the first lift and both restores, with reported GPU storage at tick 10 increasing from 993,936 to 997,248 bytes. This follow-up covers image changes only. The earlier interval statistics still describe the original build.

## Final build

The final door runs, idle, tour and three image streams used one Windows release. I verified that the packaged `game.exe` and `game.dat` match the supplied `final.exe` and data by SHA-256. The [digest record](door-final-digests.txt) includes the binaries, evidence files and every PNG grouped by identical bytes. Executable identity comes from the launch record and the files supplied for review. The CSV headers do not carry a binary hash.

### Matched images

I checked the 453 PNGs from `gi-door-end` against the decoded 1280 × 720 representatives above. The eight distinct hashes all matched known representatives. The [three-view clip](door-final.mp4) shows off, shared and indirect-only from left to right. I inspected the first lift at video indices 30–31, corresponding to PNGs 040–041. The clip scales each view to 640 × 360 and plays at 30 updates/s. Use the original pixels for comparisons and the separate timing runs for pauses.

- Sealed 010–040 and 081–120 have identical off and shared PNGs, including the seam. All 71 indirect-only images are entirely black.
- Open 041–080 and 121–160 have 910,445 positive indirect pixels each. Every open pair changes 910,142 combined pixels, 910,140 by more than one code, with peak difference 89. All 25,200 matte pixels respond. The dark bench control is unchanged in indirect-only.
- The first return to each pose matches its first image in all streams. Open off variants differ by one code in 15 or 16 pixels. Open shared 136–160 differ from 041 by one code in eight pixels. Indirect-only has exactly one image per pose.

### Final timing

All 85 members of [door-final.zip](door-final.zip) and [final-desktop.zip](final-desktop.zip) matched their saved source files byte for byte. I recalculated all absolute, paired and per-trial statistics in [final-desktop.json](final-desktop.json) directly from the CSVs. All 42 runs had 120 matched frame intervals with the same tick, sequence, elapsed-sum and RTX 4070 resolution checks as above. None reported drops, pacing, skips or fallback in the recorded samples. The door used `orders16` and a fixed lamp. The separate idle and tour trials used `temporal16`. All used adaptive sites and 168 directions for GI.

| Paired increment over off (ms) | Pairs | Mean | Median | P95 | P99 | Maximum |
|---|---:|---:|---:|---:|---:|---:|
| Door shared | 360 | 1.771417 | 0.04850 | 0.8020 | 1.8522 | 211.1651 |
| Idle lookup | 720 | 0.105476 | 0.05235 | 0.6835 | 0.9231 | 1.2829 |
| Idle shared | 720 | 0.103115 | 0.05410 | 0.6601 | 0.8911 | 1.0838 |
| Tour lookup | 720 | 0.045894 | 0.04290 | 0.3997 | 0.5700 | 0.6941 |
| Tour shared | 720 | 0.600538 | 0.59125 | 1.1353 | 1.4743 | 1.6561 |

Door trial means were +1.808879, +1.830193 and +1.675178 ms. Off averaged 0.982960 ms and shared 2.754376 ms. The first lift at interval 43 took 207.6770, 212.2917 and 193.8104 ms in shared, **+203.425533 ms** on average over off. Recording at 42 added 202.958067 ms on average. The GPU increment averaged 0.155573 ms across the run. Restored close and reopen at 83 and 123 averaged +1.281833 and +1.002667 ms. Removing just the three first lifts gives +0.076844 ms as a diagnostic. Their cost counts toward the verdict. The first lift builds a second solution, then both returns report restoration. Reported CPU storage reaches 17,583,668 bytes and sampled GPU storage reaches 997,248 bytes.

Tour trial means were +0.557452, +0.641948 and +0.602215 ms. The short tour meets the [desktop mean and P95 screen](../ACCEPTANCE.md). Idle means were +0.106235, +0.106011 and +0.097098 ms. The pooled idle result misses 0.1 ms by 0.003115 ms. This is a small miss with one trial below the threshold. The door mean exceeds 1 ms despite a passing P95. These short trials cannot establish sustained performance.

### Repeat the final checks

From the repository root in a fresh PowerShell session, extract the supplied Windows package to a new folder and use a distinct output folder per rerun. Run one executable at a time. The first loop records PNGs and the second records CSVs without capture. The last command runs separate idle and tour trials.

```powershell
$root = (Get-Location).Path
$out = Join-Path $root ".cache/door-review"
New-Item -ItemType Directory -Path $out -ErrorAction Stop | Out-Null
Expand-Archive -LiteralPath ".cache/Afterlight-Gallery-Windows.zip" -DestinationPath "$out/game"
$game = "$out/game/game.exe"
Get-FileHash -Algorithm SHA256 -LiteralPath $game,"$out/game/game.dat"
$env:AFTERLIGHT_SUSTAIN = $null
$env:AFTERLIGHT_MEASURE = $null
$env:AFTERLIGHT_RECEIVER = "adaptive"
$env:AFTERLIGHT_ROUTE = "door"
$env:AFTERLIGHT_SAMPLER = "orders16"
Push-Location "$out/game"
try {
    foreach ($mode in "off","shared","shared-indirect") {
        $env:AFTERLIGHT_MODE = $mode
        $env:AFTERLIGHT_CAPTURE = "$out/$mode"
        & $game *> "$out/$mode.log"
        if ($LASTEXITCODE) { throw "Capture failed for $mode" }
    }
    $env:AFTERLIGHT_CAPTURE = $null
    $i = 0
    foreach ($mode in "off","shared","shared","off","off","shared") {
        $env:AFTERLIGHT_MODE = $mode
        $env:AFTERLIGHT_MEASURE = "$out/$i-$mode.csv"
        & $game *> "$out/$i-$mode.log"
        if ($LASTEXITCODE) { throw "Timing failed for $mode" }
        $i++
    }
} finally {
    Pop-Location
    $env:AFTERLIGHT_CAPTURE = $null
    $env:AFTERLIGHT_MEASURE = $null
}
python tools/gi-production/receivers.py $game "$out/desktop" --temporal16
```

Recompute door increments from the `ns` column as 1−0, 2−3 and 5−4 at the same tick. Divide by 1,000,000 for milliseconds and pool the 360 differences before taking percentiles. For the other routes, [receivers.py](../../../../tools/gi-production/receivers.py) pairs each mode with off in trial and occurrence order. Extracting [final-desktop.zip](final-desktop.zip) into a separate directory and passing that directory with `--temporal16 --reuse` recalculates the summary without running the game. Exact digest matches identify saved evidence. Repeat renders may change a few edge pixels as described above.
