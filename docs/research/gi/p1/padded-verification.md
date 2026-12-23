# Independent verification of padded publication

**The published Gallery passes the desktop blackout, return and point checks. Moving P95 misses by 0.412 ms.** Small changes in light can disappear after conversion to eight-bit texels. These results apply to the measured Gallery and its fixed geometry.

I compared the saved RTX 4070 game in `.cache/gi-published-game2` with its output under `.cache/gi-pub2-captures` and `.cache/gi-published-desktop2`. I replayed the lighting calculations separately using the incident package from that generated game. This review launched no new rendering or timing runs.

| Artifact | SHA-256 |
|---|---|
| game.exe | `1d9c07464110f91f9566e3b0c328da220bdbc22f2851dcaaf2beef51102dd090` |
| game.dat | `4e4bd345f4ef025bc5cb471751d82423bc6a8998311b6977746f41e9553a35aa` |
| [Tour video](published-padded.mp4) | `6fbd9411f268f55c4b092e55e0366b090a66b62c1f0c2365d9b1d8ef0da52ba2` |

## Motion and blackout

The [per-frame counts](padded-frames.txt) follow the [original comparison rules](compact-verification.md#motion-and-blackout) using decoded 1280 × 720 PNGs. The first comparison uses the old area off control. The unpadded columns use the [previous original-triangle trial](published-verification.md). The final four coordinates bound the pixels differing by more than one RGB code between unpadded and padded shared captures. An inverted box means none.

- All 363 off frames match the area off control exactly. All 36 frames from 325 through 360 match off exactly with the lamp out. At frame 361, 894,313 pixels again differ by more than one code.
- Every consecutive pair changes in both arms. Frames 370–372 repeat 10–12 exactly in each arm. The separate idle lookup and shared smoke PNGs at frame 12 have identical hashes.
- Each of the 327 lit frames has at least 825,624 pixels differing from off by more than one code. The average absolute channel difference over lit frames is 15.4787 codes. Across the lit sequence, 950,904 pixels change by more than one code between the two shared builds, with a maximum difference of eight. At frame 110 the largest changes lie near the step and bench. The largest affected pixel count is 25,550 at frame 248, on the right edge of the reflector view. The repair affects other contacts beyond the original floor probe.
- At 110 the plinth and bench are visibly warmer. Contact darkening remains weak. The close-up at 248 still shows jagged edges. Ambient light remains during the lamp outage, and the brighter room returns immediately at 361.

FFmpeg decoded all 363 H.264 frames at 2560 × 720 and 30 frames per second, lasting 12.1 seconds. Against the corresponding off and shared PNGs stacked left to right and converted to YUV420p, the minimum per-frame average PSNR was 49.25 dB. This checks ordering and encoding fidelity. The PNGs determine exact equality.

## Lighting and precision

The separately replayed [original points](padded-compact.txt) and [additional points](padded-holdout.txt) match the saved results, excluding the diagnostic source hash, added quantization output and variable constructor allocation counts. All 124,560 site comparisons with dense shared lighting matched, and no compact chart diagonal disagreed.

I also emulated [publication](../../../../tools/gi-production/testdata/published_atlas.go.txt) before interpolation. The [quantized results](padded-quantized.txt) use a separate copy of the [verifier](../../../../tools/gi-production/verify/truth/candidate.go). To reproduce, after the compact comparison assigns `values = got`, clone the values with `slices.Clone(got)`. Check every channel is in [0, 1], then replace each channel `x` in the clone with `matrix.Float(byte(x*255+.5))/255`. Evaluate `s.bilinear(p, clone, levels)` and report its luminance. Run the [two probe commands](compact-recovery.md#replay) and compare with each fine reference. This models linear RGBA8 texels with ideal bilinear filtering. It excludes hardware UV precision, material response and display mapping.

| Probe set | Float normalized absolute error | RGBA8 normalized absolute error | Largest absolute RGBA8 bias |
|---|---:|---:|---:|
| Original | 1.6750% | 1.7116% | 2.414% |
| Additional | 2.0846% | 2.2147% | 4.604% |

All 17 lit points fit the 5% screen and all three sealed points remain zero. The step probe changes from −10.87% in the [unpadded holdout](compact-holdout.md) to −0.97% with padding and −1.32% with padding plus RGBA8.

The pier measurements expose a limitation. At Pier-inner 39–40 the reference dims by 0.00006814, while RGBA8 reconstructs the same 0.09725791 twice. At EastPier 101–102 the reference rises by 0.00012181 and the RGBA8 response is only +0.00000303. A pointwise brightness pass cannot establish smooth temporal response.

## Timing and memory

All 36 CSVs and 36 logs in the [archive](published-desktop.zip) match the working copies byte for byte. The [independent replay](padded-timecheck.txt) agrees with all 450 statistics in the [summary](published-desktop.json) using the [pairing rules](compact-verification.md#timing). Each arm has 720 matched frames at 720p on each route. All blocks have consecutive ticks 34–153 and sequences 33–152, zero dropped timestamps and correct elapsed sums. No logged skips or fallbacks occurred.

| Route and mode | Host mean ms | Mean delta ms | Paired P95 ms | GPU mean delta ms |
|---|---:|---:|---:|---:|
| Idle off | 1.003936 | — | — | — |
| Idle lookup | 1.055377 | +0.051442 | +0.6745 | +0.129790 |
| Idle shared | 1.043387 | +0.039452 | +0.6728 | +0.117985 |
| Tour off | 1.060574 | — | — | — |
| Tour lookup | 1.058556 | −0.002018 | +0.4939 | −0.002612 |
| Tour shared | 1.987242 | +0.926668 | +1.9120 | +0.004506 |

Shared tour trial means were +1.298464, +0.723174 and +0.758365 ms. Corresponding paired P95 values were +2.3647, +1.2704 and +1.4930 ms. The moving mean is below 1 ms with little margin. The first trial pushes the pooled P95 past 1.5 ms. The host idle mean fits 0.1 ms, though its GPU delta exceeds that amount. Host and GPU clocks overlap. The published solve and transfer preparation run in CPU setup, which the CSV's recording column excludes. The small recording delta of +0.035396 ms cannot price that work. Collect setup, wait and submit times before assigning the bottleneck.

The logged 157,392 uploaded bytes on a moving update include 147,456 image bytes and 9,936 bytes of chart addressing. The addressing stays fixed after initialization, yet each new revision copies it again. The [image write path](../../../../src/rendering/gpu_image_write_ring_vulkan.go) also copies the patch into a temporary heap allocation and can reserve 4 MiB per active swapchain slot in the measured build. The desktop GPU counter of 384,736 bytes accounts for the texture, 828 vertices and indices, and three 9,952-byte buffers. Charging all three initial staging reservations gives 21,128,168 bytes including the 8,160,520 CPU bytes. This estimate excludes allocation overhead and transients. Actual incremental staging depends on reuse by the baseline renderer. Peak residency and sustained qualification remain open.

The trial handles a fixed paired-triangle layout with unique, flat-shaded meshes. The image packer rejects values outside [0, 1], and the diagnostic draw path can panic on unavailable data. Lights still come from the selected view. More general geometry, lights outside that selection, bright HDR sources and recovery from failed publication require separate checks.
