# Independent compact trial verification

**The moving mean passes the desktop screen, but the paired P95 and idle mean miss.** The [additional Gallery points](compact-holdout.md) also expose a floor error. This review covers the second Gaussian trial on the RTX 4070. It uses the saved PNGs and raw measurement blocks from separate runs.

## Motion and blackout

The [tour](compact-motion.mp4) uses the same camera and lamp path in each arm. At frame 110 the bench, limestone floor and plinth brighten and warm. The blue metal remains distinct. Contact shading is weak, especially below the plinth and bench feet. The turn through frames 148–150 exposes the red wall at the left edge. Stair-stepping remains visible along the plinth and panel edges. By frame 214 the wall fills most of the view. The lamp is off in frame 326, with ambient light still visible, and on again at 361.

The [frame counts](compact-frames.txt) come from decoded 1280 × 720 PNGs, before video encoding. All 363 GI-off frames match [the earlier area control](recovery.md) pixel for pixel. Every frame after the first differs from its predecessor in both modes. Frames 370–372 match 10–12 exactly in both modes.

| Frames | Count | Shared versus off, pixels above one code per frame | Mean absolute RGB code difference | Largest channel difference |
|---|---:|---:|---:|---:|
| 10–324 and 361–372 | 327 | 825,584–921,600 | 15.50653 | 176 |
| 325–360 | 36 | 0–12 | 0.00185 | 112 |

During blackout every compact shared frame matches the earlier area shared frame exactly. Both shared implementations differ from off by 151 pixels above one code across 35 of 36 frames. Counting one-code differences too, all 36 frames differ. This rules out a new blackout regression from compaction on this path. The cause of the residual remains open. Image differences alone cannot separate lighting from raster coverage.

To repeat the check, follow the [capture procedure](recovery.md#reproduction) with the compact build and `AFTERLIGHT_SAMPLER=compact` in separate off and shared directories. Keep the area controls for comparison. Decode frames 010 through 372 in order as opaque RGBA8. Hash the concatenated top-to-bottom pixel bytes of each stream. For each comparison count pixels with any unequal RGB channel. The `gt1` column requires at least one channel differing by more than one code. `sum_abs_rgb` sums absolute channel differences, and `max_abs_channel` is the largest single difference. Divide summed differences by 2,764,800 per frame for the mean. Previous and loop columns use offsets of one and 360 frames, with −1 where unavailable. The last column compares area shared against compact shared.

## Timing

The independent replay parsed all 36 CSVs and their logs under `.cache/gi-compact-desktop`. Each block had 120 timed submissions at ticks 34–153 and sequences 33–152, zero drops, matching elapsed sums and a 1280 × 720 raster. The 60-tick log checks showed 6,228 sites and 10,026 donors for both active arms. Only the moving shared arm updated continuously. No fallback or skipped faces appeared.

| Route and arm | Host mean ms | Paired mean ms | Paired P95 ms | GPU mean delta ms | Three mirrored trial means, host delta ms |
|---|---:|---:|---:|---:|---|
| Idle off | 1.015197 | — | — | — | — |
| Idle lookup | 1.334208 | +0.319012 | +1.5047 | +0.404341 | +0.657691, +0.144542, +0.154803 |
| Idle shared | 1.135936 | +0.120739 | +1.4783 | +0.209308 | +0.003853, +0.231881, +0.126485 |
| Tour off | 1.232843 | — | — | — | — |
| Tour lookup | 1.360108 | +0.127266 | +1.4946 | +0.141957 | +0.043725, +0.047370, +0.290701 |
| Tour shared | 1.735213 | +0.502370 | +1.5316 | +0.225794 | +0.346220, +0.356615, +0.804275 |

Pair each mode with off by trial, first or second occurrence within a mirrored block, then tick and sequence. Compute signed nanosecond differences before converting to milliseconds. For 720 observations use ranks 684 and 713 in ascending one-based order for P95 and P99. Repeat for all six timing columns and for each 240-frame trial's host deltas. All 450 mean, median, P95, P99 and maximum values agree with the saved summary at six decimal places. Its SHA-256 is `65621424cc40cf42c0131f48f6caf8abeeb2540bbaead29b5c883893f456ffc5`.

The desktop tour shared P95 exceeds 1.5 ms by 0.0316 ms. The idle shared mean exceeds 0.1 ms by 0.020739 ms, with substantial trial variation. Host submissions overlap GPU work. These short blocks measure part of the tour before blackout and cannot establish sustained frame pacing or mobile cost.
