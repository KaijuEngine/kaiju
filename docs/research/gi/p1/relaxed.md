# Diffuse precision, frame acquisition and working memory

The [late shader](late.md) reduced the moving cost. Its opaque increment at idle remained above 0.3 ms. The next cook requested relaxed precision for the bounded diffuse coefficient and sampled indirect light. SPIR-V validation found 24 additional precision annotations. Float types remain 32 bit. The driver chooses whether to exploit these annotations. The desktop game and phone now both include the scalar gather and borrowed staging. Changing all three prevents a causal attribution of frame time to the shader alone.

## Matched 720p trials

| Platform and build | Moving mean Δ | Moving P95 Δ | Idle mean Δ |
|---|---:|---:|---:|
| [Duo 2](relaxed-duo.json) | +0.220 | +2.740 | +2.078 |
| [RTX 4070](relaxed-desktop.json) | +1.309 | +2.507 | +0.040 |
| [RTX 4070 with acquisition overlap](overlap-desktop.json) | +0.573 | +1.519 | +0.045 |

All times are milliseconds over the corresponding disabled game. [Android blocks](relaxed-duo.zip) include three rejected logs. The phone measured 27.665 ms off and 27.885 ms live moving. Frozen lookup added 1.547 ms mean and 8.688 ms P95. The [pass totals](relaxed-passes.json) and idle intervals vary too much to infer a negative update cost. The last four idle live pairs alone added 0.603, 0.610, 0.597 and 0.607 ms opaque. Retire this precision change as a complete fix for idle. [Desktop blocks](relaxed-desktop.zip) had only +0.023 ms average GPU increment in motion. The host and GPU intervals overlap.

The [overlap blocks](overlap-desktop.zip) start the CPU field solve from the captured lamp while acquiring a swapchain image. The render thread joins before uploading, checks the selected source again and owns all Vulkan operations. This diagnostic supports one non-clustered lamp and refuses a second conflicting solve. The apparent mean improvement is between runs. The P95 missed by 0.0193 ms and there is no per-update overlap counter. Do not promote the diagnostic.

## Pixel verification

In the [first replay](relaxed-frames.txt) all 363 off frames matched the old control. All 36 blackout frames matched off. Against the late shader, 2,599,811 pixel observations changed, five by more than one code and none by more than two. Both 360-tick loops matched. A spot check found all 48,541 checked matte plinth pixels changed, and no change on the 29,441 checked metal pixels.

The [overlap replay](overlap-frames.txt) and [repeat](repeat-frames.txt) lost exact disabled parity. Across each 363-frame run, 1,521 and 1,450 disabled pixel observations differed from the earlier off control. Peak channel differences reached two codes. The blackouts differed from same-build off at 400 and 299 pixels respectively, all within one code. The return poses were no longer consistently identical. Since even off bypasses the worker, do not assign the discrepancy solely to scheduling. These comparisons share one shader archive. Neither desktop precision nor these timings establish mobile image quality.

## Memory

The [Windows high-water comparison](relaxed-working-set.json) ran eight separate tour processes with [raw logs](relaxed-working-set.zip). Mean peak working set increased 17,382,400 bytes. Private bytes sampled every five milliseconds rose 17,680,384 bytes comparing the average of each process maximum. The latter can miss a brief allocation. Neither delta measures driver residency or isolates all shared costs. Do not add these numbers to the graphics counters.

In the moving game the CPU counter showed 8,160,520 bytes and the GPU counter included all active staging rings at 1,171,168 bytes desktop and 1,715,360 bytes mobile. The corresponding idle GPU counters were 646,880 and 666,784. This excludes whole-device peaks and retirement overlap. Keep the 32 MB target open.

## Reproduction

Use the [late instructions](late.md#reproduction) with `relaxed` replacing `late` and pass `--stream` to both publication builds. For acquisition overlap add `--overlap` to the desktop publication command. Use a fresh directory for each result. Run the [working set check](../../../../tools/gi-production/working_set.ps1) separately.

```powershell
./tools/gi-production/working_set.ps1 -Game .cache/gi-pub-relaxed/build/game.exe -OutputDirectory .cache/gi-peak-relaxed
```

| Measured artifact | SHA-256 |
|---|---|
| game.dat | `8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa` |
| Android session | `19c9fa8e9ed2e44823259ef27c998e3c422895be92536a0fbfe236ffbcf986a4` |
| Desktop | `c60ee778a03e2782026d19e3addc0eb0d5a973ebe29b53dd6ecb64dd64e89a68` |
| Desktop overlap | `c936439ec811d126dbef52dcb5b39e36ed6e4d1b6f87c2935fefbb23037c546f` |
