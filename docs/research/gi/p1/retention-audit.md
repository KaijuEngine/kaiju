# Independent audit of stationary opaque reuse

**The private triangle R8 Gallery passed the Windows image and pass checks at 1280 × 720.** All 1,542 PNGs matched the full renderer byte for byte. All 2,160 measured idle frames in the repeated trial omitted opaque work, including GI off. All 2,160 moving frames redrew. The result establishes a stationary optimization for both arms on the RTX 4080 SUPER. The Surface Duo 2 cost, sustained behavior and safe recovery from late changes remain open.

## Inputs and replay

I read the generated SDK copies, original captures, CSVs and logs separately from the project readers. The [evidence archive](resume-retention.zip) has 47 unique entries and SHA-256 `02b74915a1505121fdd44be96e7b4cc7f8e9231bd4ab7c450024313239ec6159`. Its nested `blocks.zip` matches the measured file exactly, SHA-256 `c2ff0343de6897422b497c337f533bc6e76fb5ce044cfd5f7a8c0f8f19979192`. Both ZIPs passed CRC checks. The archived manifests, pilot tables and replay JSON match disk. Filtering the introductory direction lines and normalizing line endings preserved the recorded frame markers. The package preserves PNG digests, with the actual image comparison performed locally.

After extracting the outer ZIP, run the standard timing replay from the repository root with `python -B tools/gi-production/retention_measure.py PATH/TO/blocks.zip`. My independent reader also checked the 73 nested entries against disk, elapsed time sums, chronological launch order, query/pass identity and per-frame pairings.

| On-disk artifact | SHA-256 |
|---|---|
| R8 game.dat, both variants | `0a7c918b309134dbcfe1515f943c92dd5c9b6f723f26b2453390ee05eef9b174` |
| Eligibility-only game.exe | `07428d31e16f1ee1f527d3b69782447d1d74096ced45575b9291505abd364c05` |
| Reuse game.exe | `43db2050e8ed0dffaa2c4fab9b41bd75d1862ca7d81c316d7a99b4bca3bc1fd4` |

The reuse executable and data match the timing archive's input record. The pilots lack separate launch-time binary manifests. Regenerating the source changes in memory reproduced the 17 eligibility files and 19 reuse files in their manifests. This was an offline audit of existing builds.

## Draw safety

All four finishes use the same basic opaque pipeline and pinned UniformSurface modules. I decoded the two SPIR-V binaries separately. The 5,672-byte vertex module uses bindings 0 and 12. The 67,832-byte fragment module uses 0, 1, 2, 3, 8 and 12. Neither reads global member 6 at byte 284, the clock omitted from the comparison. All 21 stores target outputs or function storage. I found no image stores, memory copies or atomic operations. The runtime checks the hashes of the actual modules. This argument applies only to that pair.

The private SDK compares the active parts of two 44,440-byte keys directly, within the two 64 KiB limits. It adds no attachment. Eligibility requires one ordinary selection-free view and pass, fixed attachment ownership, clears, dimensions and layouts, compatible shaders and static draws. The key includes draw order, pipeline lifetime, mesh and instance identities and revisions, raw instance values, material textures and push words, globals, descriptor and write generations, and sky, lattice and surface publications. Changes to tracked writes or resource lifetimes invalidate continuity.

I traced all four attachment stores and the three color inputs through combine and blit. A hit retains the input transitions on the graphics queue. Submission checks the command handles and order after cleanup, resource identities and write generations. The predecessor advances only on success. A rejected frame breaks the chain. The measured key size excludes surrounding bookkeeping and allocator overhead.

**Scope limit.** Once the draw has been omitted, a late rejection can panic. A resize, abandoned batch or presentation error needs a recoverable path before general use. The submission check compares captured keys again and rechecks selected live state. It relies on tracked resource mutations and equivalent rotating GPU slots. It cannot prove the contents of an externally modified buffer, aliased image or descriptor that bypasses those revisions. The synthetic tests exercise key changes, invalidation, store eligibility and abandonment. These runs did not inject actual device errors, resize during reuse or untracked writes.

## Pilots and frame identity

Each of the two builds supplied nine launches covering off, lookup and shared on idle, tour and door. Each launch had 120 rows. GPU sequences 33–152 correspond to host CSV ticks 34–153. The original door reader checked the host tick one frame early. Sequence 40 legitimately hits at host tick 41. The corrected reader uses the GPU sequence for timing and image tick for capture. I checked all nine reuse pilots with the correction.

| Route | Eligible per 120 in each arm | Other decisions |
|---|---:|---|
| Idle | 120 | None |
| Tour | 0 | 120 changed globals |
| Door | 108 | 9 sky updates and 3 cold redraws |

The probe rendered opaque on all 1,080 samples. Reuse omitted it on exactly the 684 eligible samples. Every hit reported positive GPU durations for `retained-inputs`, `combine` and `blit`, in order, with zero opaque time. Every miss recorded opaque, combine and blit, preceded by `sky_visibility` on the nine door rejections per arm. The reuse logs agree with the CSV GPU durations and report successful presentation, one selection-free scene and no dropped queries. Summed pass times never exceeded the frame query.

The single shared idle pilot reduced mean GPU time from 0.2195 to 0.1184 ms, with the original 0.10284 ms opaque pass omitted. Off also fell from 0.2084 to 0.1186 ms. Shared tour stayed at 0.2269 ms. These are separate launches with one observation per condition. Door host means reached 3.64 ms in lookup, so omission alone cannot support a host latency claim.

For the image proof I checked all PNG paths and hashes, chunk CRCs, RGB8 format, dimensions, marker order, presentation and reuse flags against the original files. Each of off, shared and shared-indirect had 151 door frames (10–160) and 363 tour frames (10–372).

* Door had 139 hits per arm. The sky updates at 41–43, 81–83 and 121–123 each forced a redraw, followed by a cold redraw at 44, 84 and 124. Each arm had exactly two distinct images. The timing pilots independently show the same transitions by sequence.
* Tour had 1,089 changed-global misses. Off and shared each had 360 distinct images, isolated indirect had 325. Every file matches the [triangle R8 control](replay-r8.md), including blackout, sealed door, reopening and lap wrap. This checks the final captured output. The proof does not contain a separate still-idle image series or raw attachment dumps.

## Repeated timings

Each route has three trials of six launches. Off, lookup and shared run in mirrored order, with the middle trial starting in reverse. I paired corresponding positions within each arm's two launches by trial and GPU sequence. Each comparison has 720 differences. P95 is the 684th sorted difference. The 4,320 rows have contiguous sequences, positive host, recording, present and GPU durations, zero pacing and drops, and matching scene counts. Tick 60 reports zero faces when disabled and 276 faces with 6,228 sites in the active arms, with no skips or fallback.

| Route and arm minus off | Host mean / P95 ms | GPU mean / P95 ms | Record mean / P95 ms |
|---|---:|---:|---:|
| Idle lookup | +0.00789 / +0.0662 | −0.000086 / +0.001344 | +0.00531 / +0.0343 |
| Idle shared | +0.00797 / +0.0738 | −0.000073 / +0.001376 | +0.00438 / +0.0344 |
| Tour lookup | +0.00180 / +0.0589 | +0.012279 / +0.013984 | −0.00067 / +0.0303 |
| Tour shared | +0.72315 / +0.8340 | +0.012061 / +0.013920 | +0.72190 / +0.8145 |

Idle GPU means were 0.11842 ms off and 0.11834 ms shared. Combine still consumed about 0.1063 ms. The retained input query averaged about 66 ns in shared. Idle shared host differences by trial were −0.00187, +0.02629 and −0.00050 ms. Treat small signed differences as noise. The repeated comparison measures GI overhead with retention active in both arms. Only the pilots directly compare retention against always drawing.

Moving GPU means were 0.21494 ms off and 0.22700 ms shared. Opaque alone rose from 0.09848 to 0.11077 ms. Shared host differences by trial were +0.72027, +0.73652 and +0.71265 ms. Nearly all the additional host time appears in recording. These short timing windows cover part of the tour. The complete lap is covered by the separate image proof.
