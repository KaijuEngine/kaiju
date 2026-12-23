# Independent desktop review of the adaptive 16-order game

**The return poses match exactly in every mode. Blackout still has small coverage differences.** The indirect-only display falls to at most one code in every channel on the first dark frame and stays there. The largest off versus shared difference during blackout is 112 codes at the edge of the red panel. That discrepancy should remain visible in comparisons of the complete renderer.

The [movie](current16-motion.mp4) has 363 frames at 30 updates per second, with off on the left and shared on the right. Its 1920 × 540 preview is downscaled. This review uses all 1,089 original 1280 × 720 PNGs, including a separate indirect-only pass. The [frame counts](current16-frames.txt) precede compression. No timing or device qualification follows from these captures.

## What changes

- **Lit response.** Every one of 327 lit frames changed at least 826,057 pixels by more than one code between off and shared. Frame 361 restores 895,699 such changes after blackout. The indirect-only view shows a warm floor and plinth, a dark recess and black metal. Jagged edges and weak contact detail remain visible. The broad warm response warrants review against full-frame references.
- **Metal and matte surfaces.** At frames 27, 110, 148 and 310, the [fixed interior rectangles](stable-verification.md#pixels) cover 51,746 metal pixels, including a highlight reaching code 248. All were exactly black in indirect-only. Off versus shared differed on 31 metal pixels, all by one code at most. Every one of 92,571 matte plinth samples was nonzero in indirect-only and changed in shared.
- **Motion.** No consecutive PNGs repeated in any stream. Frames 370–372 matched 10–12 exactly in all three modes. This checks only three repeated poses.
- **Blackout.** Frames 325–360 contain 33,177,600 indirect-only pixel observations. Of these, 8,367,935 have at least one channel at code 1, with every other channel either 0 or 1. No channel exceeds 1. The diagnostic image consequently fails exact RGB zero. It cannot measure sub-code residuals or substitute for [linear field checks](temporal-verification.md).

## Edge coverage

Off versus shared differed at 162,814 pixel observations during blackout. Only 151 exceeded one code, spread over 35 of 36 frames with a maximum of 12 per frame. A separate bounded 3 × 3 neighborhood check found a local discontinuity at least as large as the discrepancy at all 151 positions in one of the two images. At 128 positions that local contrast exceeded 12 codes. The largest difference, frame 326 at (613,219), changed RGB (132,25,15) to (120,126,127) on the left silhouette of the red panel. The indirect-only image has no comparable bright residual.

During lit motion, 567 pixel observations lost more than one code in at least one channel when GI was enabled. Of these, 560 were near a contrast edge. Only 135 observations changed by more than one code where the indirect-only pass was black, 123 near an edge. Conversely, 289 observations had indirect-only energy above one code without a corresponding combined change above one code. This is a coverage diagnostic. Nonlinear display response, separate passes and raster boundaries prevent exact inference of transport from these differences.

## Earlier temporal trial

The earlier [published field](temporal-verification.md) and the current ordinary adaptive renderer use different display paths and versions of temporal feedback. Matching frame numbers across them tests output drift. It cannot isolate the cost or effect of a single change.

| Comparison over 363 frames | Differing pixel observations | Above one code | Largest channel difference |
|---|---:|---:|---:|
| Off vs earlier area off | 180 | 0 | 1 |
| Off vs earlier temporal off | 188 | 0 | 1 |
| Shared vs earlier temporal shared | 82,487,890 | 8,441,151 | 175 |

The shared comparison averaged 0.1595 absolute codes per channel. Of 1,294 observations above 16 codes, 1,290 were near an edge, including all 110 during blackout. The two shared outputs differ in substantial areas at low amplitudes. The isolated high-contrast differences require separate coverage work.

At logged ticks 10, 60 and 180 both active modes report 9, 59 and 179 updates with feedback ages 8, 58 and 48. Both report 6,228 sites, 10,048 donors, 16 orders, 8,553,072 CPU bytes, 993,936 GPU bytes and 74,736 uploaded bytes. Off reports zero sites and updates. No sampled state reports a skip or fallback.

## Replay and counts

Use the [standard game workflow](../../../../tools/gi-production/PLAY.md) with a matching build. Set a fresh absolute `AFTERLIGHT_CAPTURE` directory for each mode. Run [desktop.py](../../../../tools/gi-production/desktop.py) with `off`, `shared` and `shared-indirect` separately, passing `--route tour --receiver adaptive --sampler temporal16 --project .cache/gi-current16 --reuse`. Keep capture separate from timing. The earlier controls used area off and the first published temporal off and shared captures.

Decode frames 010–372 as opaque RGBA8. Hash concatenated pixels in row and frame order. Count a pixel once when any RGB channel differs. Columns containing `gt1` or `gt16` use strict thresholds of 1 or 16. The darker count uses any decrease exceeding one. Dim means the largest indirect-only channel is at most one. Loop columns compare 360 frames earlier. Negative counts mark unavailable pairs. For the broad edge screen, flag a neighbor contrast over 12 codes in any current mode at linear pixel offsets ±1, ±1280, ±1279 or ±1281, skipping out-of-array offsets and horizontal wrap. The separate blackout check bounds both x and y explicitly.

| Artifact | SHA-256 |
|---|---|
| game.exe | `acaccf760cc487f7a011a8baef6c86e59e21426e25b5b26f5f9b47c239da7fbe` |
| game.dat | `59fc230bd4e8cf38978264534813815e8828d80d89ebf6defc0c4e3225e2d296` |
| Preview | `40bff2db5d9913329fd4e554d0bc76802bdc678585603297d11d8384b098f8ac` |
