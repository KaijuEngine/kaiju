# Independent desktop review of constant material inputs

**The short desktop timing screen passes. Exact blackout and loop repeatability fail.** All observed differences during blackout are one code in one channel. No change reached the selected metallic highlights. The repeated pose and disabled controls also drift by one code, which limits attribution.

## What changed

I compared the generated game to the [interleaved build](balanced-verification.md). The incident code and asset archive are unchanged. The new Vulkan loader replaces two recognized fragment programs for this fixed Gallery. Both the ordinary and receiver shaders use [verified material defaults](../../../../tools/gi-production/verify/parity/specialize.py). Thus the off arm includes the specialization. The timing comparisons isolate GI within that build.

Both replacement binaries are embedded in the executable and pass `spirv-val --target-env vulkan1.0`. Comparing disassembly with the archived shaders showed three implicit samples replaced by constant copies, new constants and padding. The inputs were black emission, white occlusion/roughness/metallic and a flat normal with red and green equal to 128/255. Base color sampling, specular equations, shadows and the receiver fetch were unchanged. This check covers the five known material graphs only.

## Desktop timing

I matched all 36 logs and 36 CSVs in the [archive](stable-desktop.zip) to the working files byte for byte. Independent recomputation reproduced all 450 [summary statistics](stable-desktop.json). The RTX 4070 rendered 1280 × 720. Each mode and route contributed six blocks of 120 measured submissions after warmup, with consecutive ticks 34–153, sequences 33–152, valid timestamps, correct elapsed sums and no drops. Pair by route, trial, first or second occurrence in the mirrored order, sequence and tick. Apply the [nearest-rank rules](compact-verification.md#timing) after subtraction.

| Mode | Mean host ms | Paired mean Δ ms | Paired P95 Δ ms | GPU mean Δ ms |
|---|---:|---:|---:|---:|
| Idle off | 0.933931 | — | — | — |
| Idle lookup | 0.977543 | +0.043613 | +0.6964 | +0.070161 |
| Idle shared | 0.980338 | +0.046408 | +0.6886 | +0.063279 |
| Tour off | 0.996610 | — | — | — |
| Tour lookup | 1.043374 | +0.046764 | +0.5967 | +0.098564 |
| Tour shared | 1.240776 | +0.244166 | +0.8432 | +0.105275 |

Tour shared trial means were +0.225345, +0.228332 and +0.278820 ms. Their P95 values were +0.8368, +0.8432 and +0.8386 ms. Idle shared trial means were +0.051893, +0.045425 and +0.041905 ms. Each fits the desktop limits. Host and GPU intervals overlap. The timed interval ends before blackout. Sustained performance, mobile behavior and the cost against an unmodified renderer require separate evidence.

At ticks 10 and 60 every moving shared log reported 9 and 59 for both `EarlySolves` and `Updates`. Both reached 179 at capture tick 180. Idle shared reported one of each. Lookup updated once with zero early solves. Off reported zero for both. No sampled tick reported a skip, recomputation or fallback. Shared motion reported 6,228 sites, 10,026 donors, 8,160,520 retained CPU bytes, 1,171,168 GPU bytes with staging and 147,456 uploaded bytes. Idle shared reported 646,880 GPU bytes and zero uploads at sampled ticks. These values omit peak and driver overhead.

## Pixels

The [movie](stable-motion.mp4) decodes to 363 H.264 frames at 2560 × 720 and 30 updates per second, off left and shared right. The minimum per-frame average PSNR against stacked source pairs converted to YUV420p was 49.26 dB. All [counts](stable-frames.txt) use the original opaque PNGs.

| Comparison | Differing pixel observations | Frames affected | Max channel difference |
|---|---:|---:|---:|
| Off versus area off | 115 | 25 | 1 |
| Off versus relaxed off | 115 | 25 | 1 |
| Off versus balanced off | 197 | 29 | 1 |
| Shared versus relaxed shared | 747,103 | 214 | 2 |
| Shared versus balanced shared | 677,311 | 202 | 2 |
| Shared versus off at 325–360 | 293 | 31 of 36 | 1 |

Only six pixel observations differed by two codes against balanced shared. During blackout, same-build differences peaked at 25 pixels per frame. Red fell from 46 to 45 on 93 observations and from 45 to 44 on 65. Some changes went in the other direction. Balanced had exact blackout agreement. Repeat poses 370–372 versus 10–12 differ by 0, 2, 0 pixels for off and 0, 0, 2 pixels for shared. All four differences were one code.

Every one of 327 lit frames changed at least 825,625 pixels by more than one code against off. The lamp returns at 361 with 894,315 such changes. Neither stream repeats a consecutive frame. The tile edges remain jagged and contact shading is weak.

All 51,746 tested metal pixels matched across both modes of both stable and balanced, including a highlight reaching code 248. All 92,571 plinth pixels changed between stable off and shared. These interior samples leave other surfaces and silhouettes unverified. Rectangles below are half-open and use top-left pixel coordinates.

| Frame | Monolith | Bench foot | Plinth |
|---|---|---|---|
| 27 | (394,211)–(452,380) | (748,468)–(760,509) | (359,428)–(476,533) |
| 110 | (190,177)–(267,410) | (698,534)–(716,601) | (113,461)–(319,637) |
| 148 | (560,180)–(610,409) | — | (470,485)–(644,620) |
| 310 | (550,211)–(615,378) | — | (494,420)–(652,550) |

## Reproduction

From the repository root use fresh output directories. To replay saved timings, extract the archive into an empty directory and use it as the second argument to `receivers.py` with `--published --reuse`.

```powershell
python -B tools/gi-production/publish.py .cache/gi-stable --relaxed --stream --overlap --inline
python -B tools/gi-production/receivers.py .cache/gi-stable/build/game.exe .cache/gi-stable-desktop --published
```

Follow the separate [capture procedure](recovery.md#reproduction) with receiver `published`, modes `off` and `shared` and [pixel rules](compact-verification.md#motion-and-blackout). Decode 010–372 as RGBA8. Hash concatenated rows from top to bottom in frame order. The first comparison uses area off. Columns with `gt1` count pixels with any channel differing by more than one code. Coordinates bound those pixels against balanced shared, with inverted bounds for none. Loop columns use a 360-frame offset. The last two columns count newly different pixels among those identical between balanced modes, followed by the size of that set.

| Artifact | SHA-256 |
|---|---|
| game.exe | `08c07ca44f83ac55aec83075bc330eb89e43c3ac1998b9998918e51a1875b7f7` |
| game.dat | `8c2a45c4137682507d57269ce26bc166b07b3adc535c703e7e42f23dfab944aa` |
| Summary | `e07924abc8b9927e9b018da52752d8ce3e12ae26b47768487f61863b0b8bd94d` |
