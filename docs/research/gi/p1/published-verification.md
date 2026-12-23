# Independent verification of original-triangle publication

**The lamp switches at the expected frames. Strict pixel equality remains open.** During blackout, shared and off agree exactly in 26 of 36 frames. The remaining 10 frames differ by one code in a single channel at 65 pixels combined. No pixel differs by more than one code. The earlier [subdivided comparison](compact-verification.md) had 151 differences above one code and a maximum of 112.

## Inputs and method

This is the first dynamic filtered build in `.cache/gi-publish-test` before any repair of buried sites. It writes linear RGBA8 samples into 16 × 16 chart cells, leaving an unused margin with no replicated edge texels. The executable and game data had these SHA-256 digests when inspected.

| File | SHA-256 |
|---|---|
| game.exe | `5328760a9ec59acfd88c92f4b0fc7b693a97f4e2d414b6dd7cf27cc7733dba68` |
| game.dat | `4e4bd345f4ef025bc5cb471751d82423bc6a8998311b6977746f41e9553a35aa` |

The 10, 60 and 180 tick logs show 276 faces, 6,228 sites, 10,026 donors, 8,160,432 CPU bytes, 384,736 GPU bytes and 157,392 bytes uploaded per sampled update. They show updates at all three ticks, zero skips and no fallback. Off reports zero sites and updates. These counters do not bound peak memory.

For the [frame counts](published-frames.txt), decode original 1280 × 720 PNGs from `.cache/gi-published-captures/{off,shared}`, frames 010–372. Use the [same pixel rules](compact-verification.md#motion-and-blackout) and the same area off control. The last four columns compare the earlier compact shared stream against the published shared stream, counting changed pixels and pixels above one code, then summing absolute RGB differences and recording the largest absolute channel difference. All SHA-256 values at the end of the file use decoded, concatenated, opaque RGBA8 frames.

## Tour and controls

- The earlier area off and this build's off differ at 25 pixels across frames 153–157. All are one-code differences in one channel. The other 358 off frames match exactly.
- All 327 lit frames show at least 825,619 pixels differing by more than one code between this build's shared and off. The mean absolute RGB difference is 15.46864 codes. The largest individual channel difference is 47.
- Shared equals off exactly at the start and end of blackout, frames 325 and 360. The 65 residuals occur at 329 and 331–339. Shared minus off has 56 red, four green and three blue decreases, and one red and one blue increase. Many lie on the floor. The signed differences and the off control warrant another off repeat and a zero-atlas comparison through the same active material before attributing the residual to GI.
- On frame 361, 894,313 pixels again differ by more than one code. All 362 consecutive pairs change in both arms. Frames 370–372 repeat 10–12 exactly in both.

In the [tour](published-motion.mp4), the matte bench and plinth brighten while the metallic monolith keeps a blue tint. The turn exposes the red reflector at the left of frame 149, then brings it to the right of frame 214. The ambient term remains visible during blackout. Weak contact shading at the bench legs and plinth and jagged panel edges remain visible. On lit frames the published and compact shared results differ by more than one code at 5,146,961 pixels across the sequence. Interpolation, quantization and geometry coverage all change between these builds. The [floor diagnostics](compact-holdout.md) remain relevant.

## Short timing check

The single shared RTX 4070 block in `.cache/gi-publish-first.csv` covers ticks 34–153 at 720p. Its 120 consecutive submissions have zero drops and sum to 306.907 ms. Host submission intervals average 2.55756 ms with a 3.40150 ms P95. GPU time averages 0.41512 ms. There is no paired off arm in this file and it covers neither blackout nor the entire turn. No incremental cost, thermal qualification or sustained throughput can be inferred from that block.
