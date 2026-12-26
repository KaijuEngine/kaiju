# Kaiju real-time GI for desktop and mobile

**2026-12-26 06:15 UTC | Milestone 6 | Mobile renderer priority.**
GI-off attribution and reproducible controls in [DUO_BASELINE](DUO_BASELINE.md).
All 19 reports recomputed from raw samples. Local manifest
.cache/scgi/off-evidence-final.sha256 pins 195 files including final tools.
Owner ordered a local investigation commit before implementing fixes to
the GI-off mobile renderer. No GI-on optimization until reporting back.
No change to goals, scene, native 1080p or quality. Keep 11 desktop and
two mobile GI performance interventions on record. Milestone 7 pending.

The in-flight counter check finished. Corrected M6mc 0.88971/0.88712
FPS Low vs M6l 0.79987/0.79563. Warm median/p95 1062.582/1694.543 ms,
patches 849.365/998.891. Off 6.53593/6.52061 FPS, warm 125.480/295.944 ms.
All 1824 timed frames exceed 33.33 ms. Corrected group counts complete
through startup, shifts and geometry changes. Independent check in
.cache/scgi/independent-mobile6m/corrected.txt. Motion belongs to M6m
before the stats fix, both builds have the same game.dat and paired
SPIR-V. Keep both APKs and previous M6l control. Rerun verification with
python -B .cache/scgi/duo-low6mc/verify.py. Guarded command and logs in
duo-low6mc/timings.ps1 and timings.log, table duo6mc-table.md.
114 RAM samples, minimum 1165640 kB. Interactive restored on M6mc,
keyguard showing, 59% and 41 C. Device runs finished at 06:14 UTC.

06:01 UTC M6mc first paired timing complete. Corrected 457/457
snapshots per arm, including startup. All 456 poses matched M6l.
0.88971 FPS Low, 1061.813/1682.212 ms, patches 848.208/1007.659.
GI-off 6.53593 FPS, 125.464/293.289 ms, no patch time or updates.
Memory minimum 1234216 kB on and 1592788 kB off. Warm runs next in
the same controller. GI tuning held. No renderer changes until the
investigation checkpoint requested at 05:52 UTC.

05:54 UTC. Independent-mobile6m/audit.md confirms original motion
912/912 exact, 152 desktop preset endpoints matched, both ARM64 libraries
include identical paired shader. Corrected four-timing controller still
running under memory guard. Verify with duo-low6mc/verify.py on return.
Desktop instrumentation from trace6m/run matched input stats and poses
for 456 frames. trace6m/stats.log counts 126.77M and 174.00M node
visits in four sample ages each at approach and first wall reset.
Instrumented and regular paired compute outputs matched on all eight
dispatches. These are desktop operation counts, not phone timings.
No further GI tuning. GI-off table rebuilt from the 19 raw reports with
baseline_cost.py and baseline_table.py, including workload checks and
10 negative tests. Await the in-flight phone verification, then commit
the investigation locally before any renderer fixes.

**OWNER REDIRECT | 2026-12-26 05:52 UTC | Milestone 6.**
Finish only in-flight M6m verification and associated checks. Then
commit the GI-off investigation report, tools, controls and evidence
notes locally before new renderer work. No push. Prioritize fixing
the mobile renderer on the unchanged GI-disabled 1080p Shared route.
Keep scene, materials, lighting, shadows and visual quality intact.
Require matched timings, motion comparisons and independent checks.
Report improvements and remaining costs before resuming GI tuning.
No change to stop rule, safeguards, targets or cumulative attempts
(11 desktop, 2 mobile GI tuning). M6mc guarded timing session active.
No new GI optimization started.

**ACTIVE | 2026-12-26 05:49 UTC | Milestone 6.** Owner-requested
GI-off investigation reported. Continue verification of intervention 2,
no new tuning trial. Corrected group counter player SHA-256
b65421ade5473ee9fec9854318b3b3f347675ef76f1034edc72a3d1d9b20469a.
Controller .cache/scgi/duo-low6mc/timings.ps1 on physical Duo 2,
first launch 05:47 UTC. 1080p Low software on/off, then warm on/off.
Same archive and bounce SPIR-V as M6m. Verify all 456 group counts per
run and unchanged pose, workload and quality against the retained M6l
control. Original M6m motion under independent review. Separately
count traversal operations on desktop from Shared using an isolated
instrumentation overlay. No change in benchmark or lighting intended.
Keep M6l and M6k. Apply stop rule before any further intervention.

**2026-12-26 05:46 UTC | Milestone 6 | GI-off attribution complete.**
[GI-off report](DUO_BASELINE.md) and [controls](../../../tools/scgi-quality/BASELINE.md).
Local pre-investigation checkpoint 52cb5faeefc77d564745ff3308397b9eb476d51c.
Diagnostics separate and uncommitted. Unchanged 1080p Shared GI-off
6.47-6.53 FPS. Fragment lighting dominates. Shadow visibility costs
far more than generating maps in these controls. Texture loads coincide
with all 40 intervals >=250 ms in base1. No scene-equivalent control
meets 30. Recommend profiling shadow visibility and per-light work at
matched quality before reducing geometry. GI-on remains paused for the
owner-directed report. No change to milestones, targets or attempt history.

Independent timing review completed, 19 x 456, see .cache/scgi/
independent-off/audit.md and second.md. Separate receiver-free capture
matched all 456 original GI-off raw frames exactly. Saved project valid
before and after, 140/140 editable. off-evidence.sha256 pins 194 files.
Memory guard 154 readings, minimum 962372 kB. Exact pre-investigation
M6m APK restored interactive, keyguard showing, ADB reachable, battery
63%, 41 C. All device runs done. No GI-on launches since redirect.
11 desktop interventions, 2 mobile, no reset. M6k desktop and M6l Low
remain the verified builds. M6m is provisional pending corrected counts,
warm repeat and independent review. Counter-corrected APK untested.
No third mobile intervention. Milestone 7 pending.

05:31 UTC GI-off diagnostics. Independent-off/audit.md verified
all 5472 positions in the initial 12 routes. No scene-preserving
control reached 30. Removing dormant receiver code with GI already
disabled 87.820 ms opaque. Forcing incident visibility to 1 while still
drawing shadow maps 56.658 ms opaque. Direct and crossed controls
pending. No production changes or further GI-on work.

05:25 UTC GI-off first suite complete. Warm baseline 6.531 FPS vs
6.532, no opaque 18.767 FPS, full geometry with constant color including
masked 18.826. Empty draw lists 6.039 ms elapsed, GPU 5.829, combine
4.547 vs ~17 with the normal scene. No shadow-map draws 6.863 FPS,
no combine draw 7.351. Visibility and image work held in these last
two. 12 reports in duo-offp1. Independent review requested. Duo-offp2
shader cost matrix started. No change to benchmark archive, game
project or production renderer during this investigation.

05:17 UTC. Same 456 positions, same candidate triangles, hidden counts
and texture loads on every frame across eight controls. Flat solid
Studio shading with alpha-tested surfaces unchanged 7.779 ms opaque
vs 100.940 baseline. Including masked 2.395 ms (drops cutout coverage).
Center quarter scissor 25.899 ms. Reversed outer draw order 103.252 ms.
PBR fragment work dominates. Independent off-only shader follow-up ready.
Generated base fragments reproduce all 126 opaque and 13 masked Studio
binaries exactly. Plan compile controls for no receiver code, constant
light visibility and no direct-light accumulation, including crossed
variants. Check the GI-off receiver omission at matched pixels. APK
duo-offp2 49a7936c79c2ff7e02aaf7e003aece50b7ea6d087e066aec38bb6a409a4dbc81.
No changes to Studio assets, game archive or production settings.

05:09 UTC matched GI-off suite part 1. All 456 poses per arm matched.
Keeping candidate counts and streaming, opaque mean 100.940 ms base,
1.714 ms one-pixel scissor, 0.922 ms no opaque GPU draws. Thin control
retained 66,975 of 191,414 triangles on average after visibility.
Opaque 31.634 ms, whole game 12.037 FPS. No opaque draws 18.767 FPS.
Geometry density and surviving pixel coverage interact. Test unchanged
geometry with flat shading, alternate draw order, shadow and composition
draw omissions and an empty draw stream, then repeat base. No proposed
target change. Guard restored interactive after batch 1 at 68%, 41 C.

05:04 UTC baseline isolated with timestamps. Off control base1 6.532
FPS, 456/456 poses matched M6l, median/p95 126.1/297.8 ms. Mean opaque
100.94, combine 17.01, shadow draws 7.95. Visibility GPU 3.00 ms vs
111.47 ms CPU inclusive, previous-frame GPU correlation 0.965. Exclude
overlap. 166 raster loads on 51 frames, mean load time 160.2 ms on
those frames, all 40 intervals >=250 ms loaded images. Mean submitted
191414 opaque triangles, 81.8 calls. Independent controls underway.
Reference .cache/scgi/duo-offp1/off-red-measure-base1.costs.json.
This narrows the cause at 05:04 UTC, no GI-on intervention.

05:01 UTC owner redirect checkpoint. Prior M6m controller finished the
one in-flight capture then exited at the intentional duplicate guard.
All 912 original 1080p readbacks matched M6e after digest verification.
No GI-on repeat launched. Interactive restored, keyguard showing, 69%,
40 C. First GI-off measurements on the same guarded phone are running
under .cache/scgi/duo-offp1. APK SHA-256
6970117ec18a6a23f4faab99a781b185e2e5f082a23a1b99f4cad34f93aa4d51.
Controller off-red-measure-base1.ps1. First set base, clip to 1×1, omit
opaque color draws, and deterministic hash subset after visibility.
Main raster and output unchanged. Handoff deadlines and earlier attempts
intact. No patch to the game archive or production renderer for diagnostics.

**ACTIVE · 04:58 UTC · GI-off attribution on Duo 2.** Local checkpoint
52cb5faeefc77d564745ff3308397b9eb476d51c. Owner redirect 04:52 UTC.
No further GI-on tests. GI-off baseline investigation started 04:54 UTC.
First matched diagnostic suite, no optimizations. Use the separate APK
in duo-offp1 with tools/scgi-quality/baseline.py and unchanged Shared
archive, off-preflight.json 140/140 editable. Compare 456 frames after
48 warmup, off-red only, to M6l. Instrument actual visibility GPU work
and CPU wait, PNG decode and texture setup. Hold those inputs fixed
while changing opaque draw density, scissor, shading, order, shadow draws
and composition individually. Include empty geometry floor and repeat
control. Report before resuming GI-on. No milestone or target changes.

**OWNER REDIRECT · 2026-12-26 04:53 UTC · Milestone 6.** Pause
GI-on tuning. Make a local implementation checkpoint, then prioritize
the Duo 2 GI-off baseline. Isolate renderer cost from scene density
with separate matched diagnostics. Preserve Shared and the 1920×1080
Low route. Report findings and limitations before returning to GI-on.
Desktop 11 interventions, mobile 2, no resets. Last repeatable Low gain
04:31 UTC, M6l. No third mobile tuning attempt. Milestone 7 pending.

M6m provisional first timing only, no warm repeat or independent signoff.
The in-flight guarded matched capture is finishing. The controller's
duplicate-output interlock has reserved off-red-measure-low6m so no
further launches follow. That directory is a marker, not a run.
Restore interactive mode and check the lock screen on completion.
M6m on-device trial reports 0.887 FPS, with 25 workgroup counts missing.
The staged code uses the identical SPIR-V and records groups at preparation.
The separate counter-corrected APK in duo-low6mc has not run. A warm
repeat with correct counts and independent verification are outstanding.
All 152 native full-scene desktop preset checks exact, all 8 patch
binaries reproduced. m6m-go-test.txt and m6m-vulkan.txt passed.
Last fully checked mobile player duo-low6l/original-tour.apk, measurements
duo6l-table.md and independent-mobile6l/audit.md. M6k desktop repeat
and motion controls remain intact. All evidence under .cache/scgi.
No benchmark data, private device files or signing keys belong in Git.

04:45 UTC M6m approach 2. 0.887 FPS, 1061.040/1708.600 ms, GPU
1048.814/1197.796 ms, patches 849.511/1005.838 ms, 456 poses matched.
Guard minimum 1036784 kB. First profile shows a reporting limitation
specific to the trial. The trial sets PatchSiteGroups in recordPatches
after preparePatches copies stats for reporting. 431 samples match the
expected ceil(sites/32), all four shifts and 21 geometry changes report
zero despite patch timestamps. Preserve raw results, set the count at
preparation when integrating. Capture and warm retest underway.
Independent-mobile6l/audit.md passed. Warm throughput and matched frames
required before crediting the M6m improvement.

04:34 UTC M6m second mobile trial guard started 04:33:44.
APK 7d41bfb1917d4731ac86c45d45b9ca91ce7447fad63853c2d6a25ae2bb1451cf.
See duo-low6m/on-red-measure-low6m.ps1, duo6m-src/trial.py and
memory.json. SPIR-V validated. 637-site desktop Vulkan parity including
reset and padded final group passed for both mobile variants (serial.txt,
pair.txt). All seven main shader compiles byte-identical. M6l selected
only on bounded first-bounce software path, all other paths unchanged.
M6l 6-run guard completed 04:33 UTC, final off 6.52 FPS, 126.111/303.903 ms,
73% and 40 C, restored interactive and keyguard. Independent M6l review
pending. No third approach. Last confirmed mobile gain 04:31 UTC.

**ACTIVE · 04:31 UTC · Milestone 6.** Repeatable progress on Duo 2
at 04:31 UTC. M6l warm repeat 0.80 FPS, median/p95 1195.801/1846.276 ms,
GPU 1180.068/1321.135 ms, patches 981.888/1128.928 ms. Matched 456.
Keep the exact Android first-bounce SPIR-V. Unresolved mobile Low at
30 then 60. M6l first approach retained. M6m second mobile hypothesis
will distribute two directions per site across adjacent lanes instead
of tracing them serially, sum in original order. Test in a private
build vs M6l. Same software tree, rays and scene. No third intervention
without checking results and stop rule. Last M6l off repeat finishing.

04:19 UTC. M6l exact 912/912 raw readbacks on both 1080p arms vs
M6e. All poses, scene changes, volume and controls verified. Hardlink
only after indexed digest verification. tools/scgi-quality/mobile_reuse.py
reproduced report.go exactly, SHA-256 57fc963a570c23f56df7e4335c36cbf6d77077275b6848825c4297a98e6f873b.
duo6l-low-review.mp4 off left, on right, 456 frames at 24 Hz, 19 s.
First paired off 6.53 FPS, 125.735/290.328 ms. GPU 118.665/192.512 ms
including opaque 93.763/161.260, no patches. Warm retest running.
Mobile 1 approach still, desktop 11 retained.

03:59 UTC M6l mobile attempt 1. First timed 456-pose 1080p Low
software run vs M6e matched poses, settings and statistics. 0.80 FPS,
1194.842/1773.429 ms median/p95, GPU 1180.250/1318.395 ms, patches
979.787/1127.447 ms vs prior 1046.34/1048.535 median. 442.796 s patches
of 541.780 s GPU, 570.091 s elapsed. All frames missed 30. This isolates
a modest link-fetch effect at best. Prioritize verifying the repeat
before crediting a gain. Guard minimum 955840 kB, 36 C at end. Matched
captures and repeats under the same guard now in progress in duo-low6l.
No second approach. Independent desktop timing repeat in
independent-motion6k/repeat.md. M6k 120.11 FPS exterior (3.7964642 s,
6.134/15.988 ms, max 291.0) and 188.98 interior (3.946/11.195).
All 266 sparse checks matched. Keep frame pacing open.

03:53 UTC M6j/k desktop all four presets matched. 19 native
endpoints per lower preset and scene, 19 Ultra exterior, full Ultra
interior, all matched. Independent Ultra motion and timing checks in
independent-motion6k/audit.md. 155 files pinned in m6k-final.sha256.
Repeat from the retained .cache/scgi/City6k/build and Room6k/build
with SCGI_ACTION=measure, SCGI_VARIANT=red, SCGI_QUALITY=Ultra,
SCGI_BACKEND=hardware, SCGI_MODE=off then on and a new absolute
SCGI_OUTPUT per process. See tools/scgi-quality/README.md and
m6k-pacing.md for interval reporting. Independent fresh timing requested.
Prior Duo 2 M6e also missed 30 and 60 on every GI-off frame.
M6l still timing, no new mobile interventions.

03:49 UTC M6l phone trial 1 in flight, signed APK SHA-256
997def0855548ddcb4c3dcee84f5a2c802af31a6c1b9a8aae07436b0f0ec5635.
Archive matches QualityShared and M6e, embedded SPIR-V verified,
spirv-val and desktop Vulkan patches tests 14 passed. Overlay, trial.py,
reference.py, capture.py, verify.py and vulkan.txt in .cache/scgi/duo6l-src.
Controller duo-low6l/on-red-measure-low6l.ps1 active, first present reached
03:48:27. All thresholds unchanged. Timed run has no frame hashing.
No performance conclusion yet. Desktop independent-motion6k/audit.md
verified 3648/3648 raw and PNG frames, all 115 restorations per arm,
211/1824 M6k Ultra intervals above budget. All 21 geometry changes per
run were late. No late GPU timestamp intervals. City6k and Room6k movie
reviews 456 frames each at 24 Hz in *6k-ultra-review.mp4, 1920×540.
Original captures native 2560×1440. No Room6j timing trial.

03:45 UTC · M6 mobile Low, first performance hypothesis on the
Adreno 660. Desktop throughput above 120, still track frame pacing
and both desktop interventions. Separate unresolved target on Duo
2, 1920×1080 Shared Low, 30 then 60 FPS. Last mobile baseline M6e
off 6.53/6.54, on 0.76/0.75. GPU patch median 1046/1049 ms for
~46k sites and two directions, no feedback filter, 1,016,475 faces.
Test fetching the software BVH child link in parallel with the slab data
and selecting the continuation with no internal-node branch. Expect a
shorter dependency chain and lower patch time with exactly the same
rays, order and output. Use a private game build overlay for the trial,
compare against M6e. Retain the RAM guard and current test access.
QualityShared disk preflight 140/140 editable. No changes to game data.
Device 79%, 29 C, 3 GB free. First mobile clock starts 03:45 UTC.

**ACTIVE · 03:42 UTC · Milestone 6.** M6k second approach since
residency approval, eleventh desktop overall. Last concrete gain
03:39 UTC. City6k and Room6k 2560×1440 native Ultra RTX 4080 SUPER,
48 warmup + 456 completed frames. Exterior 126.05/124.97 FPS,
median/p95 5.914/14.999 and 6.060/15.169 ms, 63/61 intervals above
8.33 ms. Interior 185.54/192.91 FPS, 4.106/10.939 and 3.973/10.870 ms,
44/43 above budget. Off 256.75/262.53 FPS. First repeated elapsed
throughput above 120 in both scenes. Frame pacing still uneven.
Grid shifts 206/97 and 222/96 ms with 56826752 B scratch estimate.
See .cache/scgi/m6k-table.md, independent-m6k/audit.md (CPU parity),
m6k-go-test.txt and m6k-source.zip. No changes to authored content
or mobile performance path. Full motion and preset checks in progress.
Duo 2 Low 30 then 60 still open. No 120 Hz presentation claim.

03:31 UTC Trace6j-cumulative.txt. Of 1.32 s sampled in buildPatches,
0.87 s in collectRigid, including 0.57 s in refresh and 0.54 s in
Volume.collect. History.Saved 0.09 s, triangles 0.05 s. Two shifts
still cost ~0.8 s elapsed. Second residency follow-up (11 cumulative)
will refresh previously resident rigid receivers concurrently over
immutable placements, with ordered reduction unchanged. Measure time
and additional scratch. CPU path for large desktop shifts only. No
shader, sample count or Android changes. First approach saved and
M6j motion verification running.

03:29 UTC M6j first residency intervention, 10 cumulative.
Confirmed heap 0 type 4 flags 0x7 for all 25 snapshots including both
allocations. Matched 456 frames. Diagnostic 105.96 vs 82.33, same bytes.
Regular 1440p native Ultra City6j 109.29/111.94 FPS, median/p95 5.922/15.515
and 5.879/15.205 ms. GPU 6.168/7.603 and 6.141/7.590, patches 1.322/1.325
vs M6i 4.855. 19 matched stills. Shift preparation 426.03/393.47 median.
See residency6j.txt and city6j-measure* reports. One-hour clock last
gain 03:29 UTC. Profile shifts on same build before next intervention.

03:25 UTC Memory6i diagnostic matched all 456 exterior control frames
at 82.33 FPS. Both successful bindings in city6i-binding-on-red.err
matched the actual snapshot handles, sizes 341835776/342884352, bits
0x1f, type 2 heap 1 flags 0x6. Type 4 is eligible. First intervention
under this approval (10 desktop overall), M6j, prefer mapped coherent
device-local cache storage for desktop cascades via the existing allocator.
Preserve fallback and Android. Test the actual binding and costs, including
history migration, against Memory6i and regular uninstrumented City6i.

**ACTIVE · 2026-12-26 03:23 UTC · Milestone 6.** Owner approved
the GPU memory residency investigation. Preserve interventions 1–9.
No new performance intervention yet. Measure the real selected Vulkan
memory type for the packed surface cache under City6i full 1440p Ultra
on RTX 4080 SUPER. Preserve the shader binaries, presets, scenes and
benchmarks. Compare to the saved 82.85 FPS baseline with GI on/off,
matched motion and independent review. Same mandatory stop rule.

**BLOCKED · 2026-12-26 03:20 UTC · Milestone 6. All GI work stopped.**
Owner direction required. Three approaches since GPU profiling
approval, nine desktop performance interventions overall. No work on
Milestone 7. Prior approvals, evidence and targets preserved.

Final trial City6i. Full exterior Ultra 2560×1440 native Vulkan queries
on RTX 4080 SUPER, 48 warmup plus 456 matched frames, 82.85 FPS.
Frame median/p95 8.922/20.267 ms, GPU 9.576/12.055 ms, patch
scope 4.855/5.750 ms, frame budget 8.33 ms. Route 5503.639
ms vs 3800 ms target. GI preparation 1190.175 ms including
141.155 ms native. Grid shifts 374.091 / 321.858 ms.
Packed writes 545352628 bytes. Peak retained rigid
payload 222701552 bytes vs 222701552 on M6h.
360/456 intervals above the target frame budget.
First preparation 2740.6017 ms outside the route.
See .cache/scgi/m6i-table.md,
m6i-traffic.json and city6i-measure-ultra-on-red/report.json. No repeat,
indoor timing on this last build or post-trial audit due to immediate stop.
Independent CPU and pre-trial checks listed below.

GPU intervention 1 M6g parallelized the 64 probe rays per face
(66.17/65.90 FPS), 2 M6h split site shading from other work (66.53/65.95),
3 M6i spread 8 or 16 rays across 8 lanes per site. All missed 120 FPS
in the full exterior. Room6h averaged 141.01/144.93 FPS with p95 above
budget. M6h reports missed 32 bytes of push constants per native probe
frame. M6i includes the tested counter fix. Keep City6i/Room6i and the
previous timed City6h/Room6h, each with its matching immutable game.dat.
m6i-final.sha256 and m6i-pretrial.sha256 in .cache/scgi identify the
reports and builds. No game or asset edits. M6e remains the last Duo
retest (0.75–0.76 FPS Low). No mobile performance changes made
during this GPU investigation. All original targets remain open.

Recommend confirming where the GPU actually reads the cache on the
RTX 4080 SUPER, then measuring device-local residency under the same
quality and motion controls. Capabilities alone cannot establish the
chosen heap or expected speedup. Alternatives are addressing the
remaining grid-shift stalls or profiling the GI-off mobile renderer.
Await owner direction before any further GI work.

03:20 UTC all pretrial work finished. Independent-motion6i/audit.md
confirmed 5472/5472 replay readbacks via independent reference decodes,
all 115 matching restoration pairs per arm and the pre-existing 096–098
exterior settling in both modes. Both game binaries and capture overlays
checked. Confirmed M6i group counts on all 912 GI-on images. Verified
city6i-ultra-review.mp4 and room6i-ultra-review.mp4, 456 frames each,
24 Hz inspection speed. Each new version matched the 114 Low, Medium
and High checkpoint images at 19 poses each across two scenes. Native
Medium/High use one lane per site, Ultra eight. m6i-pretrial.sha256
records 220 files with 15 validated build pairs, tests and audits.
Benchmark controls in tools/scgi-quality/README.md. Normal City6i/build
GI off 193.39 FPS, frame 4.919/7.485 ms, GPU 1.859/2.545, zero GI.
CPU frame times for GI off varied across builds, so do not treat small
FPS differences as conclusive. No reviewers running. Only the final
City6i native Ultra test remains, same SCGI settings as City6f below.

03:13 UTC M6i motion complete, 1824/1824 raw digests and PNGs match
the M6f control. Native exterior dispatch size 7177 to 8102 groups,
ceil(sites/8) for all 456 frames. Corrected full motion writes 545352628 B.
No quality change observed in these images. Independent full replay
review, videos and lower tier endpoint checks pending. The active
attempt is still the third GPU intervention and ninth desktop change,
untimed. No change to approval or last-progress time.

03:07 UTC M6h full motion passed 1824/1824 raw digests and PNGs
against M6f. Room6h native Ultra 141.01 and 144.93 FPS, median/p95
6.040/11.031 and 5.993/10.437 ms. Off 267.26 indoors, 210.56 exterior.
m6g-table.md, m6h-table.md, m6g-traffic.json and m6h-traffic.json
record actual timings with the M6h byte-count caveat below. Playback
uses separate ReplayCity and ReplayRoom capture builds. Independent
M6i audit under .cache/scgi/independent-m6i checked 12288 small group
cases, 552960 reads/writes, six compiled shaders and ordinary player
embedding. Build m6i-source.zip saved. Runtime review in progress.
m6-gpu-memory.txt lists RTX type 4 as host-coherent and device-local.
The first matching coherent type can instead be type 2 on heap 1
(geometry_streaming.go newGeometryBlock and findMemoryTypeImpl).
Actual memoryTypeBits and selected index not observed. This is a
future diagnostic option, no allocation change tested. Last narrowed
03:00 UTC, GPU intervention 3 pending timing.

03:00 UTC M6h timers narrowed residual. In Profile6h unsplit normal
timing the probe is 0.176 ms, site lighting 7.150 ms, filter 1.196 ms,
opaque raster 3.461 ms. Lit scratch alone 2.342 ms on a separate replay.
They differ in register use, temporal updates, cache order and dispatch
traffic. Do not infer pure traversal savings. Timed M6h reports predate
the counter fix. Third approved GPU intervention (9 cumulative) begins.
Test eight native lanes per 8-direction receiver, preserving ordered
summation for 8 and 16 samples. Fall back to one lane on larger warmup or
dispatch limit. Same normal and warmup rays and temporal update. Camera,
lighting, software path, quality and device targets unchanged. Finish all
independent work and controls before the last City6i timing. If it misses
120 FPS, stop all GI work pending direction.

02:58 UTC M6g full motion 1824 raw SHA matches, 1824 exact PNGs vs
M6f in *6g-motion* using ReplayCity6g and ReplayRoom6g. 152 endpoints
also exact. All four reference manifests are *6f-motion*.rgba.json.
All game.dat and matching images linked in the workspace are immutable
controls. Independent M6h review flagged 32 B missing per native distance
probe push in the archived M6h reports. Correct M6h full-route writes by
adding 14592 B to the reported 545338036 (545352628 B). Timing unaffected.
patchPushBytes and its preset tests fix current source. All tests passed
in m6h-count-go-test.txt. No other independent M6h finding so far. Two
GPU interventions completed, one remaining before consultation if the
desktop target is missed. Last measured improvement 02:45 UTC. Current
Profile6h and Room6h verification pending.

02:51 UTC second GPU intervention M6h (8 cumulative). Exterior
Ultra 66.53/65.95 FPS, frame median/p95 12.372/21.538 and 12.357/21.938,
GPU 12.552/15.002 and 12.603/15.081. Patch median 8.303/8.319 vs 8.413/8.416.
Slight reduction in median GPU duration but weak throughput evidence.
Receiver shader has 3 static SPIR-V ray sites vs 8 in M6g and 55 branches
vs 57 in the scratch probe. The combined shader alone does not explain
the full discrepancy. Site shader 19/19 exterior endpoints exact. Keep
m6h-source.zip. Complete checks and isolate remaining GPU work before
last intervention. No additional optimization yet.

02:48 UTC start second GPU intervention (8 cumulative). Independent
M6g audit verified probe barriers, 64 lanes and every face for 1–65535
groups. Median win with GPU p95 15.165/15.191 vs 15.060, still over
budget. Remaining bounce ~7 ms vs primary + lighting scratch ~2.3 ms.
Hypothesis: the combined native query pipeline carries other paths in
the hot receiver loop. Specialize native feedback site shading separately
from auxiliary probe and filter queries while retaining the identical
ray schedule, descriptors, previous-field reads, publication barrier and
software binaries. Include extra pipeline setup in measurement. M6g
players built and archived. Remaining saved-build motion checks continue.

02:45 UTC M6g first GPU intervention (7 cumulative), parallel native
probe. Matched City6f all 19 checkpoints. 66.17 and 65.90 FPS, 12.478/21.742
and 12.497/21.975 ms median/p95, patch scope 8.413/8.416 ms vs 9.041.
Repeatable GPU improvement, short of 120 FPS. Cross-preset and motion
checks in progress. m6g-source.zip, m6g-go-test.txt and City6g/Room6g.
Original bounce, feedback and query SPIR-V unchanged. query_feedback.spv
validated. No mobile or game asset edits. Profiling build and scripts
are separate. Removed only the disposable .cache/scgi/go-cache compiler
cache via go clean -cache for space. Preserve control game.dat files
and matching PNGs as immutable when linked.

02:41 UTC Split6f 19/19 stills exact. With separate dispatch and
synchronization the 384 probe rays took 3.993/3.800 ms, remaining bounce
7.174/7.131. These costs overlap in the unmodified shader. Independent
profile6f review verified all 75 table entries. The scratch allocation
also changes growth at frame 18, so it is unsuitable for throughput.
First approved GPU intervention, seventh cumulative. Parallelize 64
rays per probe face in one native workgroup and preserve serial addition
order. Compare City6f and Room6f matched endpoints, hardware timings and
motion. Do not change the software or mobile path.

02:37 UTC narrowed cause. Repeated Profile6f matched primary and lit
scratch paths 1.368/1.365 and 2.312/2.306 ms, much lower than the regular
7.981 ms production bounce. Patch filter 1.200, paired opaque difference
2.623. See profile6f-table.md, city6f-gpu-* and tools/scgi-quality/gpu_*.
All 19 instrumented endpoints match. Negative paired direct arithmetic
delta precludes attributing additive component costs. Isolate environment
lobes from production dispatch as a diagnostic, unchanged ray sequences
and lighting. Independent verification running. No new production changes.

**ACTIVE · 2026-12-26 02:31 UTC · Milestone 6.** Owner approved
GPU profiling after the 02:28 stop. Preserve the six previous desktop
interventions and open targets. No new interventions yet. Isolate the
native ray, lighting, filtering and reconstruction costs on the same
City6f full exterior Ultra route. Check that instrumentation preserves
the image. Keep original builds and timings intact. Last progress
02:28 UTC, third follow-up reached 63.41 FPS. Apply the stop rule to
the approved investigation and any subsequent performance changes.

**BLOCKED · 2026-12-26 02:28 UTC · Milestone 6. All GI work stopped.**
Owner direction required. Three approaches since the incremental buffer
approval, six desktop performance interventions overall. No work on
Milestone 7. Prior approvals, evidence and targets preserved.

Final trial City6f. Full exterior Ultra 2560×1440 native Vulkan queries
on RTX 4080 SUPER, 48 warmup plus 456 matched frames, 63.41 FPS.
Frame median/p95 13.137/22.382 ms, GPU 13.473/15.060 ms, patch
scope 9.041/10.132 ms, frame budget 8.33 ms. Route 7191.321
ms vs 3800 ms target. GI preparation 1245.274 ms including
148.683 ms native. Grid shifts 359.636 / 284.266 ms.
Packed writes 545338036 bytes. Peak retained rigid
payload 222701552 bytes vs 209195476 on M6e.
First preparation 2696.2943 ms outside the route.
See .cache/scgi/m6f-table.md,
m6f-traffic.json and city6f-measure-ultra-on-red/report.json. No repeat,
indoor timing on this last build or post-trial audit due to immediate stop.
Independent CPU and pre-trial checks listed below.

First follow-up retained geometry (51.49/52.83 FPS), second retained
material ranges (53.98/53.86), third retained receiver candidates over
camera shifts. All fell short of 120 exterior. M6e verified indoor average
126.98/126.01 FPS with p95 above budget. All presets and phone remain
open for final qualification. Keep executable builds in .cache/scgi/
City6f, Room6f and the fully timed City6e and Room6e, matching game.dat
in each build directory. No change to game, Stage or materials.

Recommend owner authorization for GPU timing isolation of native
traversal, lighting, patch filtering and material reconstruction before
another change. Preserve scene, samples and output. Alternative tracks
are mobile base rendering, or preventing the remaining packed allocation
growth. Keep targets, counts and all evidence. Wait for owner direction.

02:28 UTC mobile-m6e/audit.md independently confirmed all 1824 timing
samples, complete GPU timestamps and guard observations. No 33.33 ms
frames even with GI disabled. m6f-pretrial.sha256 covers 159 evidence
files including matched game archives, players, APK and independent
reviews. All reviewers finished. Only the third follow-up's City6f
exterior Ultra elapsed trial remains before applying the stop rule.
Use SCGI_ACTION=measure SCGI_VARIANT=red SCGI_MODE=on SCGI_QUALITY=Ultra
SCGI_BACKEND=hardware, fresh absolute SCGI_OUTPUT from City6f/build
with game.exe and adjacent game.dat. Compare M6e with regression.py,
times.py and traffic.py under tools/scgi-quality.

02:27 UTC checks before City6f timing. Pretrial independent verification
in .cache/scgi/independent-m6f/audit.md. Full Ultra 1824 PNGs byte-exact
vs M6b, 115/115 restored pairs per arm. Same exterior 096–098 transition
in both modes. Room software 287 differs from M5 at (294,499) by one
green level and matches M6e there. See *6f-motion* lossless replay and
identical *6e-ultra-review.mp4 content. City6f control 252.87 FPS off,
median/p95 3.676/6.217 ms, no GI uploads or preparation. City6f/Room6f
validation.json passed 134/134 and 72/72 editable. Shared 140/140, prior
Studio, Stage and Play checks in ReviewQuality/status.md. No game edits.

Duo 2 Adreno 660, Shared Low 1920×1080 software tinybvh, M6e. Identical
912 motion images vs M6a. Timings 48 warmup then 456 frames per run,
off 6.53 and 6.54 FPS, on 0.76 and 0.75. Frame median/p95 125.230/298.858
and 126.041/292.771 ms off, 1261.537/1896.634 and 1263.077/1915.859 ms on.
Median GPU patches 1046.340 and 1048.535 ms, overlapping opaque scope.
Both base and GI miss even 30 FPS. Mobile targets unchanged. No phone
tuning attempted in these three desktop interventions. Controller logs
and APK in duo-low6e. All samples over 800000 kB, minimum 1000052 kB.
Verified research app stopped, interactive mode restored and keyguard
showing at 02:26 UTC. Phone at 71%, 41 C, 3 GB free, captures retained.
Check storage before future retests. duo6e-table.md, duo6e-audit.log,
duo6e-low-review.mp4 and m6e-traffic.json retained.

02:12 UTC M6f pre-trial. Third follow-up in progress, sixth
desktop intervention overall. Test whether keeping ordered CPU receivers
across grid shifts lowers preparation enough for the full route. No
whole-game timing yet. City6f and Room6f in .cache/scgi with m6f-source.zip
and m6f-go-test.txt. Same player controls as M6e, see tools/scgi-quality.
Independent-m6f/audit.md tested all 52244186 words across 68 frames in
each of two Go configurations and saw 71171 skipped triangle callbacks
in the moving case. This does not establish elapsed time or peak memory.
152/152 native preset endpoints exact vs M6b. Software Ultra matched
19/19 exterior and 18/19 interior frames vs M5. One pixel differed by
one RGB code at indoor frame 287. The strict mismatch remains. Paired
M6e replay reproduced the same difference and matched M6f on 19/19.
See room6f-software-ultra.pixels.json, room6e-vs-5-sw.json,
room6f-vs-e-sw.json and *6f-software-ultra.state.txt. All 38 software
checkpoints have matching inputs and expected traversal. Phone and
native motion review in progress. Last cause narrowed at 02:00 UTC.

02:00 UTC concrete progress. Trace6e-cumulative.txt isolated
Volume.collect at 1.73s inclusive of 2.37s buildPatches sampled CPU,
reserve .29s, native .14s. Two grid shifts dominate preparation.
Begin third owner-approved follow-up intervention (6 cumulative).
Keep ordered CPU receiver ranges in the desktop rigid cache where a
shift preserves cell membership, regenerate ranges crossing active
grid boundaries. Require exact agreement vs portable, immutable
mesh and same pitch. No mobile or sampling changes. Current M6e
full desktop timing in m6e-table.md, matched mobile captures and
guard verified by mobile-m6e. Finish all independent work and phone
before the final timed exterior check. Stop all GI work and consult
if throughput still misses 120 FPS.

01:53 UTC M6e independent-m6e/audit.md. All 1824 GI-on/off Ultra
images exact vs M6b, including 115 restoration pairs in each arm. No
new artifacts. Existing exterior transition at 096–098 in both modes
settles by 099. Saved {city,room}6e-ultra-review.mp4 and corresponding
lossless .cache/scgi/*6e-motion* directories. 46531905 normalized words
checked including mutable textures, partial allocation failures and
changed addresses. 69/71 interior frames exceed 8.33 ms, 435/432 exterior.
6d indoor single run 124.54 FPS. Actual FPS delta between 6d and 6e modest,
reproducible reduction in reported uploads. Active attempt count 2 since
owner approval, 5 cumulative desktop. Last measured gains 01:38 UTC.
No third approach yet. Next separate profile for camera shifts.

01:39 UTC M6d 152/152 checkpoints byte-exact vs M6b. M6e stable
material ranges. Both exterior repeats 545338036 packed bytes. Native
Ultra city6e at 53.98 and 53.86 FPS (13.323/21.957 and 13.250/22.694
ms). Door writes ~8.5 MB. Room6e 126.98 and 126.01 FPS (7.014/10.472
and 7.059/11.920 ms), 140417340 bytes. First indoor repeats over 120
FPS throughput. Presentation above 60 Hz unverified. Full target open.
Independent-m6e review pending. Guarded Duo active with same Shared
archive and overlay, duo-low6e. Prior M6a 912 backup images checked
against M5 and against phone by SHA, removed only duplicate device
copies, verified 5.1 GB free and lock before replay. No GI tuning on
phone. Research APK ffaa73d1….

01:33 UTC M6d first follow-up intervention (4 cumulative). Reused
BLAS and triangle ranges after idle, 64 KiB section alignment on large
mapped buffers. Full exterior Ultra 51.49/52.83 FPS, median/p95
13.477/23.558 and 13.429/22.590 ms. 944059060 packed bytes vs
7855656532. Prepare 2693/2545 ms, of which two shifts 2108/1971 ms,
47835 histories carried at each. Frame 18 reallocation 342 MB, most
other edits 27 MB each. Independent-m6d verified 912 timings, 38/38
Ultra checkpoints and adversarial offset/error recovery. M6d-source.zip,
City6d/Room6d preserved. Target still open. Follow-up 2 (5 cumulative)
now test stable material directory and texture ranges on the same
desktop route. Invalidate on changed address, count or immutable image
identity. No preset or shader changes.

**ACTIVE · 2026-12-26 01:26 UTC · Milestone 6.** Owner approved the
persistent buffer and incremental upload investigation after the stop
below. Preserve attempts 1–3 and all goals. First hypothesis in this
follow-up (desktop intervention 4) is to retain immutable mapped tree
and triangle ranges on PC. Only reuse under matching placement and
address, after previous GPU readers finish. Test full exterior native
Ultra vs City6c at 1440p, upload bytes, frame times, motion and all
presets. Keep M6b as fully verified control. No new phone or game edits.
Start 01:26 UTC, unchanged exterior baseline 7855656532 packed bytes.
Stop after three distinct unsuccessful approaches to this investigation
or one hour without progress, including all independent work.

**BLOCKED · 2026-12-26 01:04 UTC · Milestone 6. All GI work stopped.**
Owner direction required after the third distinct desktop performance
intervention. No more experiments, verification, independent work or
Milestone 7 pending direction. Keep the original targets and counts.

Full Bistro exterior Ultra, RTX 4080 SUPER, uncapped 2560×1440 native
queries, 456 completed frames after 48 warmup. Attempt 3 City6c reached
36.73 FPS, median/p95 13.538/69.406 ms. GPU 14.040/16.014 ms,
patch scope 9.536/10.824 ms. Elapsed 12416.18 ms vs
3800 ms target. Preparation 5856.26 ms, including 246.011
ms native. Packed writes 7855656532 bytes. See .cache/scgi/
m6c-table.md, m6c-traffic.json and city6c-measure-ultra-on-red/report.json.
This is one run. Independent pretrial review only, no post-trial audit,
interior timed run or repeat after the stop. Preserve City6c/Room6c
and the fully checked M6b control in m6b-evidence.sha256.

History below. Attempt 1 cached rigid placements, 25.32–30.24 FPS
exterior vs M5 9.41, with extra retained memory. Attempt 2 reused native
geometry, 32.23–40.73 FPS exterior, 104.82–106.28 interior, at increased
GPU patch cost. Attempt 3 bypasses candidate callbacks on fully solid
groups. All three left the 120 FPS target open. Mobile 6.53–6.57 FPS
off and 0.75 FPS on, no dedicated phone intervention yet. Recommend
owner authorization for a focused follow-up on persistent packed data
and changed ranges, with GPU traversal and base mobile raster costs
separately investigated. Alternative is to prioritize patch GPU execution
or mobile GI-off first. No target reductions or milestone changes.

**ACTIVE · 2026-12-25 23:46 UTC · Milestone 6 · measured optimization.**
M1–5 independently verified. No target changes. M6 start with the
desktop scene-update path. Matched controls in M5, no changes to ray,
material, shadow, grid or sample quality. Audit each change independently
at equal inputs. All presets must be retested after shared changes.
Full targets remain open. Preserve M5 build and all earlier evidence.

23:46 UTC measured M5 scene preparation 78.50/86.24% of Ultra route
wall time interior/exterior, native build included 5.17/8.12%. Packed
uploads peak 115/342 MB, 21/23 full uploads incl. refits. Software
mobile 1047/1048 ms patches and baseline off 126/125 ms medians.
Investigate preparation first, one change at a time. No performance
attempts yet. Phone idle with interactive Low restored, keyguard on.
Separate phone storage issue 23:45, 3 GB remaining. 912 new app PNG
copies SHA verified in duo-low5/device-png.sha256. Attempt 1 shell
removal of these exact temporary duplicates denied by Android. All
912 still present. 23:46 confirmed app-owned dirs 750. Use an isolated
research app build with verified manifest, app-owned storage access
only, before more full phone captures. No restart or unlocking.

23:48 UTC phone storage resolved, attempt 2. Temporary research app
update in duo-low5/prune checked all 912 hashes against the verified
backup before removing only its own M5 PNG duplicates. Zero remain
in those two app folders. Restored M5 APK by SHA, config interactive,
keyguard on, 5.1 GB free. All images retained on PC. No open storage
attempts. Begin full exterior CPU profile (no quality changes).

23:51 UTC Trace6-profile-on-red/cpu.pprof measured 51.63s exterior
warm replay, Scene.cascades 35.86s inclusive, placement callback
11.75s, clipping 6.54s, mapMaterials 7.74s. M6 desktop cost attempt 1
starts now. Hypothesis cache rigid contributions per unchanged mesh
and transform on PC to avoid repeated coverage/transforms. Keep shader
and app behavior unchanged. Re-merge in original order, rebuild on
volume or placement changes. Compare full packed words to portable
path, then controls and matched timing. Preserve bounded phone path.

23:57 UTC attempt 1 M6. Rigid6 and Room6a, 456/456 Ultra poses
matched, 19/19 byte-identical endpoints per scene. city6a-measure{,2}
exterior 30.24/25.32 FPS vs 9.41. Per-refit med prepare 253.84,
241.11 ms vs 1822.72. room6a interior 57.80 FPS vs 29.16,
75.98 ms refit vs 584.45. Extra resident CPU memory ~209/68 MB.
Frame medians varied widely, 13.00/21.70 ms exterior, 12.83 ms
interior. Keep all. Full M5 target unresolved after one intervention.
city6a first run native build 3.033 s of 8.568 s prepare, all geometry
uploads 7.856 GB unchanged, grid shift 1297 ms. Remaining M6a endpoints
running g43:1537, phone APK build g43:1548, independent-m6 reviewing.
Exact packed snapshot test and targeted renderer tests passed.

2026-12-26 00:01 UTC. M6a archived m6a-source.zip, 200 files.
Independent native and purego randomized packed comparisons passed,
46,799,422 words per build. Present wait explains much of the variation
on repeat (14.175 ms exterior vs .104). Rigid identity does not cover
in-place vertex or UV edits. M7 must invalidate acceleration, snapshot
and cache together. Guarded Duo recheck running duo-low6a, same Low
archive SHA e361e81b…, lock on. No mobile tuning yet.

00:01 UTC M6 desktop performance attempt 2. Native build 3033 ms
out of 8568 ms preparation. Reuse unchanged world-space BLAS ranges
with a fresh TLAS mapping global primitive IDs. Expected reduced native
vertex input, scratch and build time during edits. Test insertion, motion,
replacement, removal, mask IDs, all preset motion vs M5. Keep M6a.

00:05 UTC M6a independent-m6/audit.md completed, 152/152 native
checkpoints byte-identical, 1368 timing frames matched. M6b preliminary
city6b-measure-ultra-on-red at 32.23 FPS (14.262/101.884 ms) and
6.445 s prepare with 0.290 s native build vs 3.033 s. Native inputs
106.8 MB vs estimated 2345 MB over 23 builds. Median GPU 14.884 ms
vs 13.732. No change to 7856 MB packed writes. All 456 poses matched.
Query SPIR-V validation and targeted tests passed. Both players validated
from Quality copies. No game assets changed. Keep desktop gap open,
attempt 2 still being verified. Physical phone guarded off capture done.

00:08 UTC M6b replays. Ultra repeat exterior 40.73 FPS,
13.884/68.392 ms. Room6b 104.82/106.28 FPS (7.043/26.506 and
6.908/29.079 ms). All 1824 measured poses match. Strict PNG check
failed, retained. 157 exterior and 113854 interior of 70041600
checkpoint pixels differ by 1 code only, 2/19 and 0/19 exact on
Ultra, independently reproduced. M6b candidate changes traversal
order. Independent-m6b range overlay verified 1927929 primitive IDs.
Native input savings came with GPU patch regressions 9.108 to
10.108 ms exterior and 3.614 to 4.356 interior. Whole route improved
on both tests. Guarded phone Low recheck through frame 24, minimum
857748 kB, still active. No guard change. Attempt count 2 on desktop,
full motion and lower presets pending before any further intervention.

00:15 UTC. M6a full-frame repeats now in m6a-table.md including
GI off. Interior repeat reached 95.42 FPS, 6.527/27.106 ms, median
GPU 6.210 ms vs first run 6.211. M6b comparable improvement about
10–11 FPS. GI off M6b exterior 266.27 and interior 239.55, zero work.
M6b source m6b-source.zip, builds City6b and Room6b. All 152 sparse
poses matched their M5 inputs. Strict PNG matching 44/152, detailed
numeric and motion comparisons pending. Local lossless sequences will
use D:/Kaiju-SCGI-20261226 to preserve free system disk. Repeat Lower
tier timing, CPU profile and full motion in progress. Guarded Duo at
264 after door edits. No new optimization started.

00:21 UTC M6b all 12 timed desktop controls in m6b-table.md/json.
Lower tier High/Medium/Low 45.34/50.31/58.60 exterior, 108.96/97.74/
141.05 interior FPS, 456 poses each. All 108 nonexact checkpoints max
one code per channel (see *.pixels.json). Trace6b-cumulative.txt
CPU profile 12.71s wall, buildPatches 5.33 s inclusive sampled CPU,
Scene.cascades 3.75 vs 35.86 s, collectRigid 1.83 s, appendTree .80 s,
native build .28 s. Repeated exterior patch pass 9.94 ms alone above
8.33 ms. Unified timer scopes overlap. Duo 912/912 captures reproduced
M5 byte for byte, independent check. duo6a-low-review.mp4 uses 24 Hz
review cadence. Timed repeats still active with guard, 857748 kB min.

00:33 UTC. All 5472 M6b timing samples independently checked in
independent-m6b/audit.md. Ultra full lossless motion in
D:/Kaiju-SCGI-20261226 under room6b and city6b, review movies
{room,city}6b-ultra-review.mp4. Both strict audits with --tiers ultra
and --motion-prefix passed incl. all 115 restoration pairs per arm.
The earlier frames 96–98 exterior transition settles at 99 with both
modes. Compared to M5, 912/912 off exact, Ultra 31/456 and 137/456
exact, every other RGB channel difference at most one code. 1642029
and 6563 changed pixel samples per 1680998400. No visible regression
independently observed. Timed off Duo 6.57 FPS. Guarded on run live.
Next check lower tier motion and warm phone timing. Still 2 desktop
performance interventions. Detailed procedure tools/scgi-quality/README.md.

00:46 UTC desktop M6b all 10 lossless arms restored, 4560/4560
poses matched against M5. Full city6b-audit.txt and room6b-audit.txt
pass with --motion-prefix and all four presets, GI off has zero work.
M5 byte comparisons strictly fail on 7 of 8 enabled arms, 2125/3648
frames different. *.pixels.json found 6627405/13447987200 changed
pixels, each by one 8-bit code per channel at most. No quality reduction.
All packages in go test -count=1 ./rendering/gi/... ./tinybvh ./rendering
pass with CGO_ENABLED=0 (m6b-go-test.txt). See m6b-traffic.json. Exterior
repeat 11.196 s elapsed vs 3.800 s target, 4.466 s preparation incl.
.274 s native and .025 s CPU tree work. 6.678 s GPU incl. 4.614 s
patches. Do not add overlapping scopes. GPU and preparation both
individually over budget. No isolated filter timer or bus read counter.
Mobile first 6.57/0.755 FPS off/on, repeat off 6.53, last on pending.
Desktop 2 interventions, last narrowed cause with Trace6b-cumulative.txt
00:21 UTC. Continue guarded mobile verification and preserve M6b.

00:51 UTC guarded Duo finished all six runs. QualityShared Low at
1920×1080 software, same 702 models, off median/p95 125.244/298.642
and 125.591/297.439 ms, 6.57/6.53 FPS. On 1263.000/1912.122 and
1262.129/1913.544, 0.75/0.75 FPS. Patch pass 1048 ms. Repeat sampled
GPU 572.77 s of 605.11 s elapsed, patch scope 473.76 s, GI preparation
48.54 s incl. .074 s CPU tree. 3.20 GB packed writing over 456 frames.
No mobile optimization tested. See duo6a-audit.log and duo6a-table.md.
Interactive restored and keyguard confirmed, 3 GB free, 3616972 kB
available, 73% battery. 912 phone PNGs backed up and retained on phone.
No app restart, unlock or system setting changes needed for desktop.

00:52 UTC. M6b preserved. m6b-evidence.sha256 covers 111 artifacts
including 4 desktop players, unchanged archives and 9 motion reviews.
Independent mobile-m6/audit.md confirms all 1824 timed samples and
210 distributions, below targets. No active device runs or reviewers.

00:52 UTC desktop performance attempt 3 starts. Native patch time
increased on grouped queries from 9.108 to 10.108 ms (repeat 9.937)
exterior. Hypothesis Vulkan opaque instance flags can avoid shader
candidate round trips for wholly solid groups. Re-evaluate at each TLAS
build to preserve masked materials even with a reused BLAS. No sampling
or scene changes. Compare M6b all-native controls then measure full
exterior Ultra 1440p. If the 120 FPS target remains unresolved stop
immediately, keep M6b, and consult the owner.

00:59 UTC M6c. CPU and targeted checks passed, Khronos local SDK
vulkan_core.h uses 0x4. independent-m6c/audit.md tested 1936035 IDs
incl. repeated BLAS with different flags, masked swaps and lifetime.
All 152 endpoints match M6b byte-exact across four presets. City6c
and Room6c use same validated archives. No game edits. m6c-source.zip.
Uninstrumented performance trial pending. No active phone or reviewers.

01:02 UTC M6c. Flag6c separate diagnostic counted 1789950 of
2832120 exterior faces eligible in the initial groups (37/50), 25 builds
incl. warmup and edits, city6c-coverage-ultra-on-red.err. No logging
in timed build. All 11 packages pass m6c-go-test.txt. All 456 M6c
exterior GI-off frames byte-identical to M6b. Automatic approval review
rejected launching the M6c exterior GI-on full capture to D:. No specific
reason visible in truncated tool output. Capture sequence halted, no
further external writes requested. M6c has 152/152 GI-on endpoints,
no complete motion pair. M6b preserves full motion, independent audit
and four presets. Only small local timing reports remain in planned
third exterior performance trial. Keep this limitation open.

01:03 UTC City6c GI off local timing 262.31 FPS, 3.760/6.025 ms,
456 matched poses, no GI work. Next and final allowed performance check
is City6c GI on native Ultra exterior, local measurement only.

**Milestone 5 verified · 2026-12-25 23:46 UTC.** .cache/scgi/m5-results.md,
m5-final.sha256 (70 files), m5-final-source.zip (143 files). Commands
tools/scgi-quality/README.md. QualityInterior/build and QualityExterior/build.
Independent-m5 desktop all 8,208 timings, mobile-m5 all 1,824 and ReviewQuality
authoring complete. M5 912 mobile frames exact vs M3. Warm repeated
Duo off 125.152/309.149 ms on 1265.304/1899.505, 6.49/.76 FPS.
Room5/city5/duo5 tables (lowercase filenames). Keep the strict optional
bytewise failure for 212/452, exact settled returns, documented probe
jumps, Medium range and denoise limitations. No unresolved M5 gate.

### Milestone 5 progress log, 22:36–23:46 UTC
M1–4 independently verified. No open attempts. Start with Vulkan device
query support and matching hardware vs software visibility. Implement
High and Ultra plus editable Custom per ROADMAP. Measure on full Bistro
interior and exterior, include distance, door, cache transitions, saved
preset reloads, controls and mobile Low recheck. Keep M3 and M4 versions,
do not optimize until the correctness gates pass.

22:41 UTC M5 native path on RTX 4080 SUPER confirmed. GLSL 450
rejected rayQueryEXT, resolved by GLSL 460 as used by existing driver.
Low and Medium pilot SW checks passed. New hardware modules validated for
Vulkan 1.2, reflected descriptors and Go tests passed. AlcoveQuery
query-hardware-capture-on-{low,medium,black} 360/360 PNG byte-identical
to M4 software. query-fallback-still-on-medium 15/15 exact with unavailable
query startup request, SW and HW separate timing arms. Compile new
distance, denoising and sample settings next. No unresolved failures.

22:46 UTC High (.09375, 4 rays, 5 levels, 16-frame smoothing, one
denoise pass) and Ultra (.0625, 8, 6, 8, three), both 2x warmup and
six cosine probe lobes. Generated Vulkan shaders in Stock5. Applied
only six PBR binaries and four shader layouts. QualityInterior and
QualityExterior separate from Alpha with 72+134/206 editable materials
before changes. 22:44 initial Studio save reported stale converted GLB
data in new copies. Checked all 206 graph documents, texture inputs and
IDs unchanged vs Alpha. Second approach 22:45 rebuilt packaged games
with AFTERLIGHT_REFRESH_STOCK=1 to repopulate debug assets. Studio
saves now progressing with refresh.py --blend all. Quality control code
in tools/scgi-quality awaiting installation and tests. M4 Duo build
f1024a9f... remains installed and idle. Recheck phone after shared
shader changes. No target changes or dedicated optimization.

22:54 UTC M5 pilot HW High and Ultra Room5/build plus Ultra
QualityExterior/build, 19/19 2560x1440 poses each. Full matched runs
g43:1369 (desktop series) and g43:1375 (guarded Duo 2, duo-low5 APK
ab021ccf44931f28ba890f01fa2f4b99c9606a72f9c22852761efde4c8a7e0d5,
ZIP_STORED game.dat verified against QualityShared) starting. Mobile
stock refresh 140/140 valid, no changes to tour. QualityInterior and
Exterior valid 206/206. ReviewQuality authoring checks ongoing.
22:49–51 Studio preview failures resolved. New stock vertex digest
verified via disassembly before retaining both selections. Fragment
reuse proof needed pure unary Sin/Cos, extended with negative checks.
TestShaderCorpus fixture missing two masked readonly GI bindings,
also present in saved M4 binaries per SPIRV-Cross. Regenerated reference
added only these two. go test -count=1 ./rendering ./rendering/gi/patches
./rendering/spirv ./generators/spirv ./editor/editor_embedded_content
and KAIJU_TEST_VULKAN=1 patch tests pass. No open failed attempts.
Next verify distance and denoising controls, motion, timings and independent
replay. Preserve previous versions.

22:59 UTC M5. Both 456-frame desktop GI-off arms complete.
Duo 2 GI-off 456/456 byte exact vs M3 on matched poses, minimum sample
1,264,460 kB. GI-on started 22:59:31. Room5/QualityExterior full
motion series ongoing, independent-m5 sparse checks and ReviewQuality
authoring ongoing. No timing comparisons during concurrent PC runs.
Range5-local-Ultra-on-red vs city5-ultra-hw-preview-on-red isolates the
probe on 19 exact poses. city5-distance-ultra.png/.json show change on
the far building up to 190,224 pixels. Independent raw geometry test
counts 2,092/57,600 rays past Ultra and 4,590 past High at pose 71.
Control overlays in tools/scgi-quality/control.py, analysis compare.py.
Pending High, narrow, denoise, complete motion, traversal and timing
checks. No unresolved failed attempts.

23:07 UTC M5. Independent 171 interior endpoints all modes complete.
HW/SW worst single-channel error 1/255 across all 76 pairs. Ultra
456/456 interior coverage, matched restore groups exact, all 19 poses
byte-exact vs independent replay, 21 native rebuilds, 26,194–26,966
sites. room5-ultra-review.mp4 and room5-traversal-{High,Ultra}.json.
High and Ultra distance verified on exterior. High 321,690 affected
pixels peak vs 2,507,633 when forcing two grids (same 19 poses per
control). city5-distance-high, city5-narrow PNG/JSON. App guard still
active on duo-low5. Waiting on remaining arms and independent verification.
No unresolved attempts. tools/scgi-quality/README.md has commands.

23:07:52 UTC M5 issue. Exterior Ultra motion 456/456, 23 native
builds, history 47,835 at frames 18 and 30. Strict M3 byte identity
check flagged 212 vs 452. At 23:08 first hypothesis stale lighting
or different scene. restore5 pixel and metadata audit found identical
inputs and only blue ±1/255 at one pixel (2383,639). All 114 other
restoration pairs exact including the next three, all off pairs exact.
No evidence of persistent light. Keep this numerical exception pending
independent review. Do not drop the strict check or change the goal.
No performance readings from captures.

23:09 UTC independent reviewer confirmed the lone blue value
112 vs 113, controls 112, unchanged location returns exact through
453–455. Strict bytewise check remains a failure and now collects all
mismatches before returning nonzero so no timing checks are skipped.
The required settled restoration holds. No evidence of persistent stale
lighting or a visible trail. Numerical origin unconfirmed. Separate
first three transition frames vs initial baseline differ in direct-only
too. See independent-m5. Interior High/Ultra raw vs filtered matched
19 poses each. Up to 498,879/699,675 pixels differ. Fine chair detail
preserved, smoothing varies by material. room5-denoise-{High,Ultra}.*.

23:14 UTC M5 Duo 2 duo-low5 both 456-frame replays complete. Both
match M3 duo-generation 912/912 PNGs bytewise at 1920x1080. Minimum
MemAvailable on 997,812, off 1,264,460 kB. Guarded timing pairs underway,
mobile-m5 independent check requested. Desktop High also restored all
115 bytewise pairs per scene. city5-traversal-High/Ultra peak HW vs SW
1 and 3/255, very local. Distant fixed-point reprojected RGB differences
at Ultra snaps 018,030 rise to 1.64,1.62 on scale 255, both retain
47,835 sites. Probe estimate shifts without dropout. See independent-m5.
23:10 audit helper expected native build events even in 19-pose still
mode. Corrected to require events for continuous replays and startup
for every native arm. Remaining desktop Low/Medium motion, timing, final
authoring review and independent conclusions. No active failures under
investigation. Preserve 212/452 strict mismatch in reports.

23:17 UTC independent-m5 all 18×19 stills verified. 114/114 off,
High, Ultra motion checkpoints PNG-exact vs reviewer. High shifts 005,
043 retained 41,399 sites, reprojected MAE 1.40/1.26 out of 255.
Mobile reviewer found final Low SPIR-V e8589c9e… in APK differs from
M3 32ab9c1c… despite same opcode counts and byte-identical 912 rendered
frames. No binary identity claim. First Duo off timing 126.041/303.083
ms median/p95, 6.50 FPS average, zero patch work. Warm repeats running.
ReviewQuality final checks resumed, no concurrent PC timing.

23:25 UTC ReviewQuality/status.md complete. Live and disk pass for
72/72 Interior, 134/134 Exterior and 140/140 Shared. B033 roughness
1→.42→1 with instance, B133 cutoff .5→.83→.5 with compiler. Saved
High, Custom (.125, 3 directions), Ultra 57 Play frames. Shared
approach X -2.8383→-3.25→-2.8383 changed Play RGB MAE 30.81/255,
restored game vs editor .0375, both match M3 exactly. Only review
copy needed last-opened setting for Shared. QualityInterior/build/game.exe
now identical to Room5 (preproof.exe preserved). Independent traversal
all 152 pairs done, max exterior errors 1/2/1/3 in Low through Ultra.
Smaller Medium coverage (16 m vs Low 32) darkens distant windows until
High adds probe. Preserve as gap. 9/10 full motion arms reviewed so far.
Final PC Medium, 18 solo PC timings, ongoing guarded phone timings next.

23:30 UTC M5 all 4,560 motion PNGs checked, independent 190/190 exact
checkpoints across all 10 PC arms. 9 review movies. No heavy GPU or
CPU jobs apart from solo timing since 23:27. m5-primary.json first
456 after 48 warmup. 4080 SUPER 2560×1440 uncapped, hardware Ultra
interior 6.264/43.752 ms 29.16 FPS, exterior 13.133/481.254 9.41.
Off 3.613/6.497 and 4.079/7.064. Refit frames medians 596.819
and 1838.097 ms. Duo software Low 1262.933/1897.827 0.76 FPS,
1047.335 ms median patches. All targets open. Additional timings
with g43:1483 PC and g43:1375 mobile underway. Need final independent
timing audit, preserve results and sources before proceeding.

**Milestone 4 verified · 2026-12-25 22:36 UTC.** See tools/scgi-alcove/
README.md, .cache/scgi/m4-final.sha256 and m4-final-source.zip. Play
AlcovePlay/build/game.exe. paired/results.md, paired/*-alcove-results.txt,
paired/*-alcove-on-*.mp4, paired/*-control-detail.mp4 (8x gain), original
PNGs and reports under paired. independent-m4/audit.md passed. Normal
Play independently checked ReviewPlay/status.md, graphs and Lighting in
ReviewAlcove/status.md. 3/3 editable. Reopen after an automated field
change to refresh stale inspector text. Fresh project creation checked
with AlcoveFresh. All 840 frames per platform passed, 840 independently
replayed on PC. Low and off unchanged. Steady variance remains.
Guarded final paired/duo-medium/original-tour.apk f1024a9f..., native
1080p Adreno 660 software tinybvh complete timestamp repeats warm
median/p95 ms off 25.007/25.751, Low 46.223/47.019, Medium 47.913/48.891.
These are alcove runs, no performance target retired. 23 memory samples
min 2,469,488 kB available. Research app stopped, Medium interactive
config confirmed, keyguard visible, 82%, 36 C, 5.4 GiB free on sdcard.
Preserve package verification and memory guard.

**Previously active · 2026-12-25 22:15 UTC · Milestone 4 · Medium.**
Owner authorized continued work in order. M1–3 independently verified.
M4 target an editable recessed alcove shielded from the sun and first
lit floor. Check the additional indirect bounce separately from spatial
filtering with matched poses, occlusion and light toggles, energy,
restoration, motion and timing on both platforms. Recheck Low. Preserve
the complete M3 controls, no dedicated optimization before M6. Keep physical guard, storage checks and lock intact.

22:21 UTC M4 preview. feedback.spv validated and Low SPIR-V bit exact.
Go tests rendering, patches and tinybvh passed. Alcove saved with 3/3
editable Studio graphs. First direct illumination test failed. Every
alcove-preview-* frame black even off. LightModule uses -Up, so 86
degrees from vertical does not pass through the skylight. Test 2
AlcoveSun uses 4 degrees from vertical. Resolved 22:22 UTC, sun-preview-*
shows no direct footprint in alcove or on reflector. At (1100,460) to
(1400,660) mean red DN 0 / 1.46 / 11.02 at 0/1/47 vs zero for GI
off, one bounce or black reflector. 48 dark immediately, 119 repeats.
Cache and control project .cache/scgi/AlcoveSun/build using scgi and
tools/scgi-alcove, Stage Alcove. Motion and timing, guarded Duo 2 replay
and independent verification pending. M3 controls intact.

22:25 UTC Medium stability issue. All 840 desktop motion frames passed
controls and blackout, relit frames identical. desktop-alcove-results.txt
steady equal-pose wall red swings 116.53 to 140.66 (no runaway energy).
Independent review agrees. 22:26 UTC original sequence clusters cosine
samples, leaving 125 of 256 4x4 bins empty across sixteen 64-ray windows.
First hypothesis for that swing is low-order correlation between azimuth
and radius during 32-frame integration. Test fixed-point R2 in Medium at
unchanged budget against alcove-energy-on-steady, check reduced variation
without losing reflected energy. Original source in alcove-baseline/.
Retain original AlcoveSun build, desktop-alcove and duo-medium results.

22:30 UTC stability test 1 retained. independent-m4/steady.log over 20
equal poses shows mean pixel red SD 2.124 to 1.494, wall 9.409 to 4.403,
but spatial mean in the shaded test region SD 0.536 to 0.711. No energy
growth. Low shader remains byte identical. All baseline phone and PC tests
passed, see desktop-alcove-results.txt and duo-alcove-results.txt. Setup
issue found in code review, untagged game had a panic stub. Resolved by
including the same component without build tags, launching the entry
Stage in the editor. Original material and camera Play evidence in
ReviewAlcove/status.md. Normal .cache/scgi/AlcovePlay/build/game.exe and
AlcovePair/build/game.exe match 15/15 samples. Same Stage and game.dat.
Final paired/desktop-alcove-results.txt (RTX 4080 SUPER, 1920x1080,
tinybvh SW) median/p95 ms off 0.201/0.243, Low 0.375/0.442,
Medium 1.020/1.064. All 840 motion PNGs passed. Tests incl. engine/assets
pass. Guarded final Duo replay paired/duo-medium, independent Play and
motion checks pending. No unresolved failures. Stay at M4.

**Milestone 3 verified · 2026-12-25.** Final software tinybvh Vulkan
Low on desktop and Duo 2. No hardware queries claimed. .cache/scgi/
m3-final.sha256 and m3-final-source.zip pin updated builds, including
duo-generation and GenerationTrace. AlphaInterior/Exterior 1440p and
AlphaShared 1080p, room/city/shared-review.mp4 and duo-low-review.mp4.
independent-m3/audit.md confirms all correctness, compatibility and
measurement checks and timing ledger. ReviewAlpha/status.md confirmed
346/346 editable, 29 masked, live/disk validation and Play/restoration.
alignment/audit.md verifies selected subsection. Limitations include
coarse reset noise, scene boundary and mip differences, transparent
geometry exclusions, prepass duration included only in frame clocks.
No phone frame met 33.33 ms. Full replay averages 0.7665/0.7654 FPS
on and 6.56/6.51 FPS off. All performance goals remain open.

**Previously active · 2026-12-25 20:51:22 UTC · Milestone 3 · texture residency.**
Owner approved investigation with guard and targets unchanged.
Six prior failures retained below. Verified previous guard stop via
Android exit history, no PID, installed ddbc5663 intact, USB powered
at 89%, 28 C and 3,595,156 kB available, keyguard unchanged.
Control HeapRelease and duo-release, same AlphaShared archive. Trace
actual descriptor uses after culling for ordinary and shadow draws on
desktop. Check capacity for full-resolution uploads on first need with
complete GI donor tiles and unchanged shadow coverage. Require matching
images before device trial. No physical attempt since approval yet.

20:57 UTC · DescriptorTrace-still-on-red.err and DescriptorTrace/measure.py
show the opening opaque pass requests ~998 MiB of raster maps even
after frustum culling. Test 7 hypothesis (first since consultation)
is that a current-view depth query before upload can exclude hidden
rigid opaque groups. Use exact original mips, preserve masked, blended
and shadow draws and full pre-cull GI. Check demand and exact desktop
parity against shared-motion-on-red before guarded physical deployment.

21:00 UTC · CoverageTrace query-only coverage test, still all maps
allocated. 19/19 exact PNGs and site, light, BVH and instance stats
(CoverageTrace/check.py). Estimated raster demand incl. all masked
shadow maps 837.5 MiB first frame, 640.1 next, ~352.1 indoors. Proceed
with test 7 lifetime changes. No phone trial yet.

21:03 UTC · Test 7 launching with the same guard. StreamTrace/check.py
19/19 exact desktop checkpoints, warmup mips 671,776,768 B vs
1,046,582,272 B before streaming, peak VK 1,475,203,392 B vs 1,766,097,216 B.
Targeted rendering tests pass including TestStreamedImagePreservesOffscreenDonor.
Duo 2 idle USB 90%, 28 C, 3,568,904 kB available. Control ddbc5663.
duo-resident/original-tour.apk SHA256 935e1b588a57e9ec8592c227e3341081615ddb5d7a84c990624f39f735666ba6
verified unmodified AlphaShared archive 0670acff. budget.py --share
--settle --residency, apk.py --reuse-archive --store-archive. Monitor
duo-resident/on-red-capture-res1.ps1 and companion logs. No change
to 800,000 kB limit, two consecutive samples. Six previous failures.

21:05 UTC · Test 7 PID 12748 launched 21:03:31, first render release
21:04:23 from 390,834,584 to 190,073,240 B. Guard samples 911004,
1150212, 1009352, 1115708 kB. Await capture. Independent review
independent-m3/stream7-final.txt confirms desktop 19/19 and flags extra
shadow re-recording on 269 frames. Extended desktop off replay
StreamTrace-motion-off-red vs shared-motion-off-red differs at 32 pixels
over 9/456 frames by up to 6/255 per channel. Check shadow path, retain
original outputs. See .cache/scgi/stream-motion.py and stream-diff.py.

21:10:37 UTC · Physical residency attempt 7 continues. Captured through
192, 1,430,068 kB available. First five 1080p probes and desktop pairs
in probe7.png (mean abs display differences at 320x180 from .116 to
.266/255). No guard trips. Separate shadow parity investigation started
21:04:50. Desktop HeapRelease and query-only CoverageTrace matched
all 456 GI-off PNGs. StreamTrace has 9 changed frames each arm
(stream-diff.txt), all static shadow passes recorded rather than reuse.
1. LocalTrace scoped descriptor invalidation to reloaded maps but same
extra shadow passes and pixels. 2. PinnedTrace keyed pinned GPU images,
same issue. staticShadowKey includes every caster material reference,
including ones that never bind a raster. A missing handle always rejects
the cache even for the unbound textures. Third test will key immutable
source content and filter independently of residency. Stop and consult
if unresolved. Keep original test 7 and both diagnostic builds.

21:14 UTC · Test 7 beyond previous failure at 218, through frame
312. SourceTrace third parity test eliminates all 9 GI-off outliers
through 165 and has identical first 109 frames of shadow bindings to
CoverageTrace. Targeted renderer tests pass including streamed donors
and static shadow signature independence from physical image lifetime.
Check all 456x2 against original with source-motion.py. Corrected APK
duo-source SHA256 256781fe9cded910cfaeefd8df5bc2d4f8d01d61b67595c832413ac7a1476d78
verified archived game.dat hash unchanged. Wait for both full parity
and first trial to complete before installing. Working build cache for
new tests .cache/scgi/go-cache, GOTMPDIR .cache/scgi/go-tmp.

21:17:15 UTC · Shadow parity resolved on attempt 3. SourceTrace-motion
both arms match every one of 912 original PNGs, poses and scene stats
(source-motion.py, source-motion.log). Warmup mips 671,776,768 B,
peak requested Vulkan 1,475,203,392 B. No change to the game archive.
Test 7 phone through debris restore frame 432, minimum 911,004 kB.
Await final phone report. Reviewer repeating checks.

21:19 UTC · Physical test 7 RESOLVED the startup and capture guard
blocker. First complete 456/456 1920x1080 GI-on, no fallback or skip.
duo-resident/on-red-capture-res1, Adreno 660. 61 guard samples min
911,004 kB, 37 C at finish. Closed verified app, lock screen intact.
Independent review found sites, edits, history and geometry equivalent
across all frames. SourceTrace and CoverageTrace descriptor traces also
match both arms. A separate descriptor lifetime risk surfaced in review:
setting the shadow seed after adding the streamed texture generation
discarded it. Fixed ordering and reviewer confirmed. GenerationTrace
rerunning full motion parity. Corrected duo-generation/original-tour.apk
3feedf109756d05759c74673e1c963fc29d6525139450ddddaaba2633deede24,
verified unchanged archive. Use paired captures src1 and measurements
src1,src2 with the original guard. Do not mix APKs for acceptance.
Independent review of final pairs still required. M4 not started.

21:23 UTC · GenerationTrace-motion-off-red and -on-red confirmed
912/912 PNGs exact (generation-motion.py, generation-motion.log).
Full go test -count=1 ./rendering ./rendering/gi/patches ./tinybvh
./engine/assets pass in src, CGO_ENABLED=0 (generation-tests.log).
Duo 2 final suite started 21:23:06 UTC at 33 C and 89% USB, APK
3feedf10. Guard controller .cache/scgi/duo-generation/on-red-capture-src1.ps1,
session 18599. Six runs in order on/off captures src1 then off/on
measure src1 and src2. Do not start a concurrent phone run. Check
*.ram.log and *.heap.log. Preserve active guard through completion.
No trace.py in measured builds. Whole-frame clocks include visibility
and texture upload fences. No isolated GPU timestamp for that prepass.

21:38 UTC · duo-generation/on-red-capture-src1 complete 456 PNGs
and report from Adreno 660, driver 2149654528, native 1920x1080.
Min guard 1,035,888 kB. 7 rebuilds, 14 refits, no fallbacks or skips,
46,244 sites max, 128,123,360 B peak active GI buffer, initial
preparation/BVH 2436.19/1172.69 ms. generation-platform.py on confirms
all poses and geometry. Mean absolute channel difference vs desktop
at 320x180 BOX 0.126/255, peak 34 at that display scale. See
duo-generation/on-comparison.log and m3-generation-on-platforms.json.
GI-off capture launched 21:37:44. Controller still active.
GenerationTiming (desktop phone policy, no trace) passed check.py with
GenerationTrace motion. See generation-desktop-check.log. Med/p95 frame
ms off 2.855/65.032, on 7.481/820.895. Slow geometry and recenter
frames. Separate from normal desktop timings, no optimization yet.

21:44 UTC · Matched mobile motion independently passed. 456 each at
native 1080p, no fallback, skip or GI-off work. GI-off minimum
1,212,880 kB. Display review duo-low-review.mp4 (off left, 24 fps
review only), duo-low-review-{route,edits}.png, duo-low-review.json
and independent-m3/audit.md, phonefinal7.txt and final7-*.txt. Verified
all 1,824 shared PNGs across both devices. Door closing reduces wall
gain from RGB 11.40/11.62/10.88 to 5.20/5.05/4.89. Lamp blue rises
9.89 to 14.51. Exact matched-age restoration after door and four
geometry edits. Brief coarse blotches on resets, no persistent ghosts
or global flashes. First timing in progress. Do not mark M3 verified
until both timed pairs, independent checks and runnable handoff.

22:00 UTC · Five of six final reports complete, both captures and
timing pair 1 passed tools/scgi-bistro/check.py (duo-generation/check1.txt).
Duo native Low med/p95 ms off 125.957/300.583, repeat 126.093/303.395.
On 1243.826/1892.207, patch 1044.320/1200.695. First 456 timestamps
complete, 52.083332 ns tick. Whole-game performance goals remain open.
Last timed repeat and independent timing check pending. Retain the player
and restore its research configuration to GI on interactive afterwards.
Updated tools/scgi-bistro/AUTHORING.md for reproducibility.

22:13 UTC · All six reports passed check.py. Independent timing review
pending. Warm repeat on 1242.502/1897.090, patch 1044.454/1198.599 ms.
All 1,824 timestamps complete for the two timed pairs. Guard remained
active, smallest sample across six runs 827,700 kB in last warm run.
Little margin. USB, 82%, 40 C at end. Closed research app only, verified
interactive GI-on Low config byte hash on device, keyguard visible,
3,662,076 kB available and 5.3 GB free on /sdcard. Final numbers under
.cache/scgi/duo-generation/{check2.txt,results.md}, source snapshot
m3-final-source.zip, m3-final.sha256 and replay controller and logs.
Preserve m3-source.zip and prior controls too.

**Previously BLOCKED · 2026-12-25 20:10:26 UTC · Milestone 3 · mandatory consultation.**
Stop ALL GI work until the owner explicitly directs resumption. Six
unsuccessful physical AlphaShared trials, three since authorization
of startup investigation. Guard intact. No M4 or further experiments.
Controller session 29759 terminated at the guard, no active agents.
Latest test 6 issued force-stop only for the verified research app.
Post-stop process state has not been independently checked. No reboot,
unlock, security change, relaxation of safety margin or scene reduction.

- Test 4 file-backed game.dat reached first frame. Guard tripped at
  619,700 and 609,276 kB available. First frame requested 1,918,132,352 B
  of Vulkan storage, 1,313,275,904 B for images with mipmaps.
- Test 5 read-only duplicate PNG sharing preserved 19/19 desktop poses
  and cut first-frame Vulkan requests by 257,033,472 B on the Duo 2.
  Guard tripped at 742,636 and 744,832 kB. See independent-m3/exact.txt.
- Test 6 one-time heap release and 192 MiB soft play limit (640 MiB load)
  preserved 19/19 desktop poses. Phone PID 32472 launched 20:09:20 UTC,
  managed 306,162,040 B to 183,945,592 B at first present 20:10:07.
  MemAvailable 775,424 then 727,168 kB at 20:10:13 and 20:10:26.
  Two below 800,000 kB, 13.37 s apart. No frame 0 logged, report or
  full motion. Guard exit is not evidence of a crash. See .cache/scgi/
  duo-release/on-red-capture-release1.{ram.log,stop.log,ps1,json}.
  Keep all APKs, desktop players and traces listed below. Last complete
  phone controls remain duo-section-b (smaller cut) and duo-dynamic.

Recommendation for owner consideration only. Investigate holding full
raster images only for actual draw and shadow consumers while preserving
complete pre-cull GI, exact donor tiles, all alpha tests and visible mips.
Check the working set on desktop first and require identical images before
device work. Alternative is to measure live render-target lifetimes for
safe reuse. No authorization to proceed until owner responds.

**Previously active · 2026-12-25 19:55:48 UTC · Milestone 3 · startup memory investigation.**
Owner authorized the startup investigation with the safety guard in
place and resumption in order. Three prior trials retained below.
Duo 2 connected, USB powered, 84%, 30 C, no app PID. Exit history
confirms requested stop of 25775 (1.1 GB PSS, 1.2 GB RSS). MemAvailable
3,635,452 kB, installed APK 7e73ffbc unchanged. No reboot or unlock.
Investigate the temporal overlap of resident images, staging, native
asset storage, Go heap and GI during loading with the unchanged
AlphaShared archive. Preserve guard at two successive samples below
800,000 kB, same cadence. Require desktop parity, physical motion
and measured Low controls before moving on. No new test launched yet.

20:08:55 UTC · Test 6 in progress, stop all work if unresolved.
Previous process verified stopped. 19/19 exact matching desktop checkpoints
in HeapRelease/parity.log after release. Desktop managed went from
345,049,336 B at first-packed to 194,611,448 B at first present.
Duo 2 .cache/scgi/duo-release/original-tour.apk
ddbc5663abfbf08077c9d7787dcfdb1bbabe751c02af27f7aee51bd0a2e2aeea
uses --store-archive and budget.py --share --settle via
duo-release-src/memory.json on original AlphaShared game.dat (verified).
No allocation trace ticks or timed screenshots. Guarded controller
duo-release/on-red-capture-release1.ps1 retains the two-sample 800,000 kB
guard plus stop on unreadable memory and verifies app IDs.

20:07:09 UTC · Test 5 stopped after 742,636 and 744,832 kB available,
13.54 s apart, with guard intact. Peak requested Vulkan at first frame
1,661,098,880 B (257,033,472 B saved), managed 390,977,896 B despite
137,802,032 live as of last GC. Independent checks in independent-m3,
physical logs duo-exact/on-red-capture-exact1.*. Test 6 is the last
before mandatory consultation (3 since owner reply). Hypothesis is
that the loader leaves idle Go heap pages resident through warmup.
Explicitly release those pages after the first present and limit Go
growth during play to 192 MiB, keeping the 640 MiB loading allowance.
Same policy for interactive, capture, measure and disabled arms.
Check on desktop first and compare against all 19 checkpoints.
No change to guard, content, quality or resolution.

20:05:36 UTC · Test 5 launched via duo-exact/on-red-capture-exact1.ps1
APK 43d4cc216be03e7ae0539f94cceefe729191e664f47fd533783283e8c3e4b0ba
and duo-exact-src/trace.json. Same archive hash as test 4. Guard keeps
800,000 kB threshold, two samples, same cadence, additionally stops on
unreadable samples and retries missing PID acquisition. Desktop ExactMaps
parity.log 19/19 matched sites and images, first frame Vulkan requested
1,757,249,856 B vs 2,010,527,744 for StartTrace. Material images,
texture cache and filter tests passed. Diagnostic build for startup only.
Timing must omit the trace overlay. Game overlay budget.py --share
enables immutable material PNG lookup before stage load.

20:03 UTC · 180.15 MiB identical even at encoded PNG level in
AlphaShared/Content. Saved Stage has no overrides beyond the empty
string. Test 5 (2 since consultation) will opt the packaged benchmark
into shared immutable material maps only. Compare encoded data and
effective filters, retain individual Studio graphs and independent
asset IDs on disk. No texture resizing or lossy conversion. Require
all desktop checkpoint hashes, exact site counts and measured bytes
before guarded phone verification. Keep test 4 as control.

20:01:25 UTC · Test 4 (1 since owner consultation) guard stopped
replay. Cold process 30211 launched 20:00:18, first BVH 20:01:04.700,
warmup1 20:01:07.244. 319,363,432 managed / 143,390,064 live, no
staging, 1,313,275,904 mipped images, 344,687,744 other images,
260,168,704 buffers, 1,918,132,352 B peak Vulkan requested. No crash
seen. MemAvailable 619,700 then 609,276 kB. Controller and package
stopped, verified no PID, 3,721,524 kB available at 20:02:13.
See duo-file/on-red-capture-file1.{stop,heap,ram}.log. Reached first
render with reduced managed residency but insufficient sustained margin.
Source audit found 180.15 MiB repeated identical RGBA across 928.29 MiB.
Check actual archive duplication and safe immutable image sharing before
another physical test. Two more distinct approaches at most before
another consultation.

20:00 UTC · Test 4 installed .cache/scgi/duo-file/original-tour.apk
c8a27c5db4abc77a42f6ee987178ede56f41766a00e36981f808fc8a53b665a6
using OpenArchiveSection and AAsset_openFileDescriptor64, --store-archive,
duo-file-src/trace.json. SHA256 of uncompressed archive matches AlphaShared
0670acff6c5fc9cbe35929129ad05a91276b9735bb65cc71bbcddc25ba14ffe2.
Go tests for ./engine/assets ./engine/assets/content_archive and
./platform/windowing passed after using repeat Close to check descriptor
release on Windows. Desktop trace 19/19 PNGs match prior motion.
Controller on-red-capture-file1.ps1. Guard preserved.

19:57:53 UTC · Trace .cache/scgi/StartTrace-still-on-red.err with
tools/scgi-bistro/android/{trace.py,residency.go.txt}. First desktop
frame 2,010,527,744 requested Vulkan bytes including 1,298,774,016
mipped, 451,617,792 other images, zero staging. Texture uploads already
publish individually for this workload. Android alone retains a complete
355,142,276 byte Go copy of game.dat via OpenArchiveFromBytes. Test 4
(first since consultation) will use a file-backed section of the same
APK archive and collect physical startup telemetry. Compare to earlier
managed/live heap, minimum MemAvailable, same motion and controls.
Guard and soft Go limit preserved. No physical result yet.

**Previously BLOCKED · 2026-12-25 19:48:47 UTC · Milestone 3 · mandatory consultation.**
Stop ALL GI work pending explicit owner direction. Three unsuccessful
physical Low compatibility attempts on the same final Shared route.
No fourth run, independent work, target change or M4 work authorized
while blocked. No active replay controller or independent reviews.

1. Unbounded APK stopped after image 218 on door edits. Android reported
   2.2 GB PSS, unknown exit cause, no trace.
2. Soft Go 640 MiB limit stalled at camera shift with 066 images recovered
   (000–065). Device recovered after targeted stop, no reboot.
3. Bounded coherent Vulkan snapshot with same Go limit. Desktop matched
   all 912 frames and passed independent review. BoundedShared/check.log
   also passed matched timing checks. Duo 2 launched at 19:47:42 UTC
   PID 25775 with secure keyguard intact. Test controller guard stopped
   the run after MemAvailable below 800,000 kB for two consecutive samples
   (250,776 and 337,432 kB at 19:48:33 and 19:48:47 UTC). The guard was
   a precaution after prior system thrashing, not an Android threshold.
   Load averages 0.55 and 0.46. No frame 0 in collected logs. No report.
   Controller exited 1 at line 56 with conditional package force-stop.
   No post-stop device check. Cannot infer an OS kill, hang or failed
   GPU history from the guard. See .cache/scgi/duo-replay/
   on-red-capture-bound1.{ram.log,heap.log,start.log,ps1,json} and APK.
   Retain the complete Alpha controls, BoundedShared, duo-section-b,
   duo-dynamic and partial evidence. Updated M3{Interior,Exterior,Shared}
   outputs built only, not replayed. No dedicated optimization.

Recommend owner authorize startup memory attribution on unchanged
AlphaShared before any further long run. Sample the loading phases,
native assets, Go heap, Vulkan allocations and system memory with an
app-specific safety stop. Alternative is to investigate startup from
desktop allocation traces first without touching the phone. Wait now.

Previous status follows. M1 and M2 independently
verified. Desktop Low verified. Mobile Low incomplete. Controls .cache/scgi/
Low{Shared,Interior,Exterior}/build and duo-section-b/original-tour.apk.
No optimization yet. Keep matched comparison and authoring gates open.

19:47:12 UTC · Desktop bounded compatibility parity PASSED by
BoundedShared/verify.py and independent-m3/bounded.py. 912/912 PNGs
byte-identical to original shared-motion captures, 38 checkpoints matched
independent stills. Identical sites, history counts and uploads. Active
capacity peaked at 129,200,528 B. Explicit scratch (IDs and saved sites)
peaked at 4,965,688 B vs prior 222,717,332 estimate. Excludes maps, site
growth, driver, mesh/BVH, framebuffers and PNG storage. Third physical
compatibility attempt initiated 19:47:15 UTC via .cache/scgi/duo-replay/
on-red-capture-bound1.ps1 on the designated Duo 2. No fourth trial if
unresolved. Preserve all evidence and consult immediately on failure.

19:46 UTC · Desktop bounded simulation in .cache/scgi/BoundedShared.
New mapped cascade packer measures coverage, streams placements, saves
only site words on camera shifts, then reuses one coherent Vulkan block
after a compute-to-host barrier and successful device idle. Growth destroys
old storage before allocating. Desktop retains deferred GPU history by
default. bounded.json overlay forces Android path on Windows, same
AlphaShared game.dat. KAIJU_TEST_VULKAN=1 go test -count=1 ./rendering/gi/patches
./rendering ./materials ./rendering/materialbuild ./tinybvh passed including
dirty storage and overlap tests. First 198 GI-on frames and 455 off matched
original bytes. Independent lifetime review found no blocker. Phone remains
securely locked, USB connected, 3,843,936 kB available. Research-only
--ez bistroReplay true uses Activity.setShowWhenLocked and setTurnScreenOn
without dismissing keyguard. APK .cache/scgi/duo-replay/original-tour.apk
7e73ffbc9280a69c2d32d2211daefeda54d0658d4f38be9023dd67c7c8ea3eb9
reuses the memory overlay in heap-bound. No third phone run yet. Stop the
verified test package on sustained critical memory pressure.

19:38 UTC · Owner authorized remote Duo 2 recovery subject to preserving
test access. Recovered without reboot. Session 3048 succeeded, no app
PID, ADB authorized, uptime 2d12h10m, load 0.21, battery 30 C, research
APK 85b2e6bd unchanged. Retrieved 66 PNGs through 065 and exit history
in .cache/scgi/duo-heap. Recovery dependency resolved. Two failed Low
replays carry over. Final hypothesis for compatibility is that overlapping
full-size scene snapshots exceed mobile memory during camera and door
changes. Bound the lifetime of the mapped snapshot, protect all GPU readers
and preserve patch history. Require identical Low images and bounded storage
on the existing AlphaShared desktop replay before physical testing. Keep
the same cut, motion, lights, render resolution and quality. Stop on failure.

18:50 UTC · Same recovery blocker across three consecutive goal turns.
Read-only check verified PID 22753, UID 10288 still present, 1,327,960
kB RSS, load 31.36 / 45.08 / 33.89. Session 3048 still pending.
The goal status reflects the external recovery dependency. Two distinct
mobile replay attempts remain on record. No third replay, new launch
or device restart. Wait for owner recovery or restart authorization.
After recovery check process and device state first. Preserve partial
evidence. Recommend desktop verification of bounded Vulkan lifetimes
before another device test.

18:49 UTC · Pending app stop session 3048 verified live. Read-only
status at 18:48 still saw UID 10288 PID 22753 and high load. No new
device changes, retries or restart. Owner recovery decision pending.
New evidence from .cache/scgi/heap/retention.py and retention.log
using shared-timing-on-red. Each replacement maps a whole Vulkan
buffer. vk_config.go sets maxFramesInFlight to 10 and vk_buffer_destroyer.go
queues retirement for this delay, starting one frame later on recenter
because of a pending copy. With one acquisition per frame the model
predicts three coexisting buffers at 65 (387,398,384 B), five at 219
(645,988,360 B) and seven at 221 (904,382,056 B), in addition to Go
scratch, textures and framebuffer storage. This is an allocation model
from matching desktop inputs, not measured Android residency or proof
of cause. No additional attempt. Recommend bounded snapshot lifetimes
with completion fences for all readers, first verified offline, before
any further physical load. Do not shorten safety delays or change
geometry, quality, targets or the general frame count.

18:45 UTC · Mobile replay blocked. No new launches. Owner consulted
on phone recovery, do not restart device without explicit permission.
Two runs of final 1,054,815-triangle cut failed. Unbounded original
stopped after 218. Memory hypothesis with 640 MiB soft limit reached
064.png then stalled on grid shift 65. At 18:36:16 frame 48 used
671083128 B managed, 512882608 B live. adb shell uptime at 18:40:02
showed load average 70.98. Battery 43 C at 18:41. Targeted am force-stop
requested for PID 22753 at 18:40:38, no confirmation as of 18:45.
Automatic replay controller on Windows stopped at 18:43, no new launches.
Read-only process check at 18:44 still saw 22753 rlight.research UID
10288 sleeping, RSS 1330784 kB, VmSwap 84820 kB, 31 threads, 636156 kB
available and 3232840 kB swap free. Android denied TERM to this app PID.
No device reboot performed. Preserve .cache/scgi/duo-heap and physical
on-red-capture-memory1 folder for later retrieval. Baseline launch +
soft memory limit are two distinct runs against this unresolved issue.
No more than one additional distinct attempt without consultation.
Potential cause is peak storage during cache replacement including
in-flight snapshots and transient full-scene repacking. Avoid stress
on the physical device until recovered. The production APK of the
smaller initial control remains in duo-section-b, M2 in duo-dynamic.

18:33 UTC · All three Low desktop projects independently verified in
.cache/scgi/independent-m3/audit.md. 114/114 checkpoint hashes match
production motion. 456 frames per arm verified by check.py. Review
shared-review.mp4, room-review.mp4 and city-review.mp4 (off left,
on right). Matched 456-frame recordings at 24 fps, 19 seconds each.
Phone hypothesis 1 in progress with .cache/scgi/duo-heap/original-tour.apk
85b2e6bded5adf978a602e1fe93034a476426b7ef23feef732a86a34dbadfb26,
using same AlphaShared release archive. See on-red-capture-memory1.heap.log
and tools/scgi-bistro/android/{memory_android.go.txt,budget.py} added
after m3-source.zip. Successful launch with SCGI_HEAP at 18:33:17.
No Milestone 4 work until mobile evidence is complete and verified.

18:29:39 UTC · New Duo 2 compatibility failure. The original GI-on
capture process 15652 died during door refits after PNG 218. All 219
survivors check out against desktop (independent-m3/partial.txt).
No completed report. Keep duo-bistro-low/on-red-capture-lowcut/
{process,events,exit,kill}.log and APK. Android LowMemory at 18:28:27,
2.2 GB PSS, foreground TOP death at 18:29:39, exit reason unknown,
subreason TOO MANY EMPTY PROCS, no native trace. 8.7 GB free on disk.
Last progress 18:31 UTC, confirmed process loss, not an adb timeout.
Hypothesis 1 at 18:32 UTC, large transient Go allocations during
consecutive scene rebuilds leave too little memory to coexist with
Vulkan. Use tools/scgi-bistro/android/budget.py overlay applied with
GOFLAGS=-overlay=<absolute memory.json>, 640 MiB soft Go memory limit
and capture-only heap readings. Same game.dat, shaders, inputs and
output. Test through 456 frames. If successful recheck off/on recordings
and original timing requirements under identical memory settings.
Desktop paired runs and independent authoring complete, city review
and phone comparison pending. Preserve last playable controls.

18:26 UTC · Running original Kaiju Low, Vulkan software tinybvh.
Use .cache/scgi/Alpha{Interior,Exterior,Shared}/build, AlphaMatch for
native 1440p shared cross-check. duo-bistro-low/original-tour.apk
a738d7dc5ab0b4668129c2ea7a2f532eea5f7d4f6bddf3377addce3a5ac8ddfa.
Hashes m3-builds.sha256, sources m3-source.zip. Commands and replay
layout in tools/scgi-bistro/AUTHORING.md. Paired motion, timing and
movie names use room, city and shared. 24 fps movies show matched
poses rather than measured cadence. All three desktop timings in
m3-ledger.md, 456 samples each after 48 warm frames. Median/p95 ms
off→on Interior 4.380/8.147→6.112/29.349, Exterior 3.277/5.711→
13.563/340.017 at 1440p, Shared 2.263/3.318→6.500/434.072 at 1080p.
Median geometry edit frames on 370.72, 1001.81 and 443.48 ms. Record
costs for M6. No tuning now. Full GPU times overlap patch and opaque.
Independent-m3 full-timings, alpha comparisons and alignment/audit.md
verify 18 shared native comparison poses, no substantial lost light
attributable to cut. Lower wall response closing door 10.23→5.03
display levels in Shared. Still differences due to absent surroundings
in standalone scenes. No global flash at recenter in Shared. Local
sampling noise after resets visible in shared-review-edits.png.
Vulkan spotlight axis, falloff and outside .25464, .11970, 0 (spot.log).

ReviewAlpha/status.md final authoring passed before, live, restored
and from disk 140/140, 72/72, 134/134 Studio materials on Shared,
Interior, Exterior. 29 masked graph/program cutoffs verified. Hedge
.50→.83→.50 and camera approach x −2.8383→−3.25→−2.8383, 19 Play
poses retained, restored editor vs Play MAE .0375/255. No exception.
Phone research package running off/on capture-lowcut then paired
measure-lowcut and measure-lowwarm. Off 456 exact synchronized poses,
mean cross-device RGB delta .124/255 after reducing to 320×180.
GI-on capture in progress. Await complete motion comparisons, paired
measurements, warm repeats and independent review. Restore interactive
scgi.json when finished. No unresolved failures.

18:14 UTC · Exterior preview passed second check, unchanged production
renderer via public Session.Capture. Mean abs RGB .031/255 against
game at index 023. See ReviewLow/status.md. Initial motion passes
456 frames per arm including restore windows for each desktop project.
Reviewer independently replicated all full-scene checkpoints and
replayed refreshed AlphaInterior and AlphaExterior. Off unchanged
38/38 images, corrected on changes up to 77,579 pixels by ≥3 levels
at exterior 047. See independent-m3/alpha-*.txt. Full timing underway.

Boundary revision 1 restored missing table (#071, tile error ~71→20
of 255) yet missed chair 2414 and other occluders visible on denser
approach. Attempt 2 (18:10–18:14) adds eight models in total. New
selection.py reproduces alignment/candidate-2.json. 702 models, 1,054,815
triangles. Zero missed near primaries or direct shadow blockers in
3,871,008 camera samples using solid cutouts and no blended glass.
Estimated diffuse incoming discrepancy 4.70→1.38→1.33% with white
material assumption. Distant scene still differs. Use AlphaShared
(revision 2) for render checks. Keep LowEntrance and chair-only
intermediate LowThreshold separate. Test AlphaShared first on desktop
then fixed-size Duo 2, replay independent checks and validate authoring.
All scripts in tools/scgi-bistro. No unresolved failure at a stop limit.

18:08 UTC · Editor crash resolved attempt 1. Three saves with camera
selected, no Vulkan error. See ReviewLow/Shared-view*, 2,051,673 pixels
changed at index 023 when editing camera approach x −2.8383→−3.25.
Shared, Interior and Exterior saved and live 122, 72, 134 editable of
122, 72, 134, each nine typed roles after framing.lua. Exterior preview
timed out at 18:06 UTC during concurrent desktop workload. First failure
at 30 s matches automation/session timeout. Planned second check uses
same production preview with its own 90 s worker when GPU free.

At 18:02 reviewer identified missing cutout tests on secondary and shadow
rays. Attempt 1 added Studio cutoff to cooked payload and filtered base
alpha times instance opacity in traversal. Pass desktop and physical Duo
18:07. See alpha-tests.log, alpha-go.log, duo-alpha/on-red-still-alpha1/
rays.txt. Covered 0 vs open red .302616 for shadow and secondary rays.
128×128 ray tiles omit high frequency detail and varying vertex opacity.
Blend glass does not participate in software GI. AlphaInterior and
AlphaExterior have refreshed masked graphs in isolated copies. Rerun
matched motion with updated shaders, check timings without captures.

Boundary attempt 1 in progress. selection.py --initial preserves original.
Expanded manifest in alignment/candidate.json. Six cross-file model
names collided in prepare.py, source-qualified exterior names fixed that
import failure on second check. 1,041,211 source triangles, 694 models.
Near-surface direct misses in independent CPU test 1599→1. Compare real
renders and residual shadows. LowEntrance conversion and graph publishing
using kaiju-scgi-alpha.exe. Duo 2 section b 19 frames at verified raster
and output 1920×1080 with fixed SurfaceView. Currently diagnostic duo-alpha,
replace with new verified Low release. No matched timing claim yet.

17:50–18:00 UTC · LowShared, LowInterior and LowExterior built
with play.py and game archives in each project's build folder. Controls
section-b, inside-b, outside-b off/on red, SCGI_ACTION=still (19 poses).
Full renders at 2560×1440, shared 1920×1080 on RTX 4080 SUPER. Duo
duo-section-a/on-red-still-bistro1 passed at native 1892×1344. Game
SurfaceView in tools/scgi-bistro/android/apk.py yielded a 1920×1080
first PNG (duo-section-b/check.png) on first test, replay ongoing.
Keep app identity and focus checks, use only org.kaiju.afterlight.research.
Motion runs *-move-* started. No measurement claim yet.

17:59 UTC · Two outstanding checks. First, reviewer observed missing
sun shadows #071 in Shared even with GI off. Independent screen probes
in .cache/scgi/alignment/screen.txt identify table 3256 and chairs.
Attempt 1 in progress, expand missing dining cluster then verify
shadow and bounce at shared poses. Second, isolated Shared-live.log
in ReviewLow shows a pre-existing camera inspector crash after save at
17:59:09 UTC. Vertex buffer already freed at vkCmdBindVertexBuffers.
18:00 attempt 1, camera detach evicts global frustum_box, shared by all
camera drawings. Retain this single immutable box through cache lifetime.
Test with kaiju-scgi-view.exe, repeat inspector edit, reopen and Play.
Original projects unaffected.

17:35 UTC · M3 import. Original Downloads/Renderer Stress Tests/
Bistro_v5_2.zip. .cache/scgi/orca/count.log confirms 1186/1296
meshes, 71/132 materials and README totals for interior/exterior.
Blender 5.1 Python import failed on lamp.cycles.cast_shadow at 17:31.
Native wm.fbx_import succeeded on attempt 2. Use matrices only. Raw
FBX retains 3532/2894 duplicate triangles the importer discarded,
accounting for entire count difference (transform.log). One napkin
holder has a scaling pivot to undo. 54 common shell bounds coincide
after scaling exterior by 1/1.6. Independent check and subset selection
in progress. See bistro-log.md for individual material verification.
Renderer next step is sampling textures at actual BVH hits, followed
by camera-centered cascades. No open attempt on imported counts.

17:48 UTC · Textured probes passed Windows and Duo. See mapped-tests.log
and duo-mapped/on-red-still-maps/rays.txt. Base color red and blue
0.30262 and 0.30251, emission 1.98062 and 1.97993, metal zero. LowDynamic
uses SurfaceCacheLow(), four 32³ camera-centered grids starting at
0.25 m, two rays per patch, one bounce, temporal history 64, no spatial
patch filter. Full resolution reconstruction in each PBR fragment. These
numbers and per-pixel implementation are Kaiju choices. See low-test-on-red
and duo-low-test/on-red-still-low1. 4834 sites, no fallback, direct red
floor and reflected red wall, closed door black. Duo 1892×1344
off/on 39.44/49.15 and 70.50/82.43 median/p95 ms, patch 1.38/1.58.
Cross camera shifted x to 1 via Stage then 0 then 1, .cache/scgi/cross.py.
360 matched frames per arm low-cross-{on,off}-red. 3603 sites carried
at initial x-grid crossover, 16 unchanged-scene moves. Masked shader
receiver support added after this check. 145 DXIL modules rebuilt,
stock selection flags inspected, SPIR-V and Studio reflection refreshed.

BistroShared/Interior/Exterior scenery saved and audited in .cache/scgi,
sources tools/scgi-bistro. See bistro-log.md and alignment/audit.md.
Original interiors/exteriors 70/70 and 132/132 Studio graphs, 1046609
and 2832120 triangles. Shared 460 models, 628392 triangles, 120/120
graphs, 1024 max derived maps on both desktop subset and phone. Original
full scenes uncapped. 378 threshold rays match merged full geometry.
Full exterior has additional door glass. Compare actual bounce and
boundary in motion. VirtualizedGeometry off for full mesh input, rebuild
before saving refreshed graphs. Working copies LowShared, LowInterior,
LowExterior validated preflight, archives built with stock refresh then
masked graphs saved via refresh.py with kaiju-scgi-cutout.exe. Run
play.py on these copies then archive.go with scgi. First check shared
on desktop then Duo. Full replay and M3 independent review pending.

### M2 closed · 2026-12-25 17:29 UTC

Independent replay .cache/scgi/independent-m2/audit.md reproduced
720 desktop images exactly and checked phone evidence, timings and
authoring. Both devices show wedge face red 215→230 and moving cast
shadow in all 24 sampled poses. Independent back-wall differences
across devices max 1 off and 2 on out of 255. Explicit parallel masks
resolved the swing problem on attempt 3. M2 source in m2-source.zip.
The physical Duo research APK now has interactive GI config.

Adreno 660 native 1892×1344, same settings as desktop below. Median/p95
ms in duo-dynamic.txt. First pair off 42.767/53.081, on 76.611/92.372.
Warm off 42.736/52.868, on 76.350/91.834. Warm GPU on 76.266/90.919,
nested patch compute 2.175/2.520, opaque 69.948/84.515. CPU geometry
edit prepare 77.897/113.983 including BVH 0.029/0.297. Initial prepare
61.248 including BVH 0.081. Peak GPU buffer 366876 B. Same estimate
limitations as desktop. GI-off already exceeds 33.33 ms here. Not a
Bistro result. Run tools/scgi-dynamic/check.py with on/off capture
directories and on/off measure directories for one device. All runs
passed. See desktop-audit.txt and duo-audit.txt.

### M2 development record

Control is DoorwaySplit/build and duo-size/original-tour.apk. Start
with shared per-mesh tinybvh trees, TLAS update/replacement and GPU
traversal. Use the editable moving doorway to verify a moving sun, lamp,
offscreen door, object addition, wall removal and debris substitution,
including same count. Compare ray IDs, distances and visibility before
and after each change and restoration. Replay matched GI-on and GI-off
motion and measure on desktop and Duo. Preserve M1 and obtain independent
verification before Low.

17:13 UTC · M2 renderer starts with one shared tree per skySurface,
instance-local node tests and world-space triangle intersections.
NewTLAS on count change, UpdateInstance on different mesh or matrix.
Serialize a fresh grid after geometry edits and reset all history on
source edits. Added occluded point/spot illumination. See two-tests.log
in .cache/scgi. All ten placement states passed, 315 rays per state,
including rotated/scaled instances, insert/remove and replacement.
Initial exact analytic comparison to 2 returned 2.0000002 on CPU.
Use the same 1e-5 distance tolerance as M1. Lamp red sum 19.96823
and zero blocked. Desktop-on-two and duo-two M1 smoke wall 141/5/2,
8 instances share one BLAS, 329692 GPU bytes. Phone interval median/p95
40.850/41.529 off, 72.930/74.050 on and patch GPU 2.482/2.539.
The R: build cache filled during Stage component discovery. Confirmed
241664 bytes free and cleared only Go build cache, 16.65 GB available.
Dynamic authoring in dynamic-log.md. Device dynamic ray probe and
motion edits not yet verified. No unresolved renderer failure.

**17:14:57 UTC · M2 open**. Duo-two-rays/on-red-still-m2rays/rays.txt
reports swing ray 36 expected ID 1 distance 5, GPU miss 9. Desktop
passes. Check whether conservative box padding prevents a flat AABB
from rejecting a real hit. Record every state with the same shader
before and after padding only the serialized node bounds. Retain the
M1 build, M2 smoke build and failure. Attempt 1 of 3 on this issue.

17:16:40 UTC · Attempt 1 failed. See .cache/scgi/duo-padding/
on-red-still-pads/rays.txt. Exact bounds and ±0.0002 padding each
missed all 140 rear hits in swing. All 56 door hits, 119 misses and
other nine states correct. Last progress was isolating which mesh
disappears. Attempt 2 tests whether nested traversal loses the nearest
hit across instance returns. Use one traversal loop and log the packed
swing tree from ARM, preserving the slab and triangle tests.

17:20:29 UTC · Attempt 2 failed. See linear-tests.log and
duo-linear/on-red-still-linear/rays.txt. Same 140 misses, desktop
passes. ARM serialized TLAS 345, children 354 (rear, escape 363)
and 363 (moved door), refs 0 and 1. Shared mesh 402. Rear two
world triangles and inverse transform in place, z=-2. Last progress
17:20:29. Attempt 3 tests slab rejection with parallel directions
using explicit vector intervals and zero-direction masks. Expect
196 swing hits and 119 misses. Stop all GI on any remaining failure.

17:21:53 UTC · Resolved on attempt 3. Changed only inside() from
the single-loop version to explicit parallel masks and vector intervals.
slabs-tests.log and duo-slabs/on-red-still-slabs/rays.txt both pass
3150/3150 including 196 hits and 119 misses during swing plus all 728
M1 rays. Lamp red sum 19.96823 visible, zero blocked. Hardware cause
unproven. Build using go generate ./rendering/gi/patches from src and
.cache/scgi/depth/linear.json build overlay for on-phone tests.
Dynamic Stage 27 entities/23 components, 3/3 Studio graphs and 9 links
valid. See dynamic-log.md for pending isolated round trips. Next verify
actual game motion and timings, then independent M2 verification.

17:27 UTC · M2 captures, verification in progress. Files relative to
.cache/scgi. Runnable two-play/build/game.exe with game.dat, and
duo-dynamic/original-tour.apk share data SHA 36d6ed15…54ac94.
See tools/scgi-dynamic/README.md, m2-source.zip, m2-check.py and
desktop-dynamic.mp4 and duo-dynamic.mp4 (off left, on right, replay
24 fps). m2-motion-{off,on}-red and duo-dynamic/*-red-capture-dyn1
each match all 360 poses within device, no fallback and zero updates
off. Door shut frames 125–143 black. All seven changes restore
byte-identical images at matched history age and camera. Separate
Settled/build (96 frames per change) m2-settle-on-red mean absolute
RGB change at restored poses ≤0.703/255 from warm baseline. Visible
sampling noise after resets. Small device differences in rotated
coordinates, patch counts and pixels. No timing derived from captures.

m2-oracle-on-red/stage-rays.txt compares actual runtime packed geometry
to tinybvh.Intersect (desktop separate diagnostic, Go -overlay
depth/stage.json, same game.dat and SCGI_ACTION=still). 59288 matches
across 21 states, max delta 5.365e-7. 143 rays hit wall, 36 hit wedge,
36+15 hit both fragments, full original count restored. Door blocking
rays increase 0 to 1128 then back to 0. See m2-vulkan.log.
dynamic-log.md and Dynamic/checks/authoring-results.txt record live,
saved, Studio, mesh, inspector and Play checks. 3/3 graphs editable,
no exceptions. Only lamp phase changed with inspector power 4→1→4.
Restored 15/15 Play images byte-identical. Editor vs game max 3/255.

Desktop median/p95 ms RTX 4080 SUPER 1280×720 native software traversal,
0.2 patch size, 4 rays. See desktop-dynamic.txt and desktop-{on,off}-m2.
Whole interval 0.184/0.223 off and 0.343/2.980 on. GPU on 0.329/0.414,
nested patch compute 0.137/0.157. Geometry edit CPU prepare 2.845/3.515,
of which BVH 0.003/0.021. Initial prepare/BVH 3.108/0.049. Peak 7724
patches, 364992 B GPU including 2072 B acceleration data (both peak
values), 394032 B estimated scratch and 3208 B partial CPU. Excludes
tree allocations, transient slices and in-flight retired grids. No
separate timestamp for traversal inside patch compute. No filter.

### M1 closed · 2026-12-25 17:07 UTC

Launch stall resolved on attempt 5 (2 since consultation). 12/12 distinct
release launches succeeded. Earlier issue history below. See
`.cache/scgi/independent-size/audit.md`, `duo-size/checks.json` and
`desktop-check.json`. All 720 phone capture PNGs match pre-fix motion
byte for byte. See desktop-fixed.mp4 and duo-fixed.mp4, GI off/on columns
and red/blue rows. Both sun-off arms entirely black. Matched 120-frame
poses, no fallbacks, disabled runs 0 updates. CPU vs Vulkan software rays
on RTX and physical Duo both 472 hits and 256 misses with exact IDs and
maximum distance delta 2.3841858e-7. Phone result in
duo-size-rays/on-red-still-sizerays/rays.txt. Cold preparation/BVH
ms 2.853/0.078 desktop, 35.000/0.185 phone size3. Separate diagnostic
duo-early-base reproduced default 1280×720 vs 1892×1344, zero callbacks.
duo-early-fixed matched native 1892×1344 and completed. The initial
native size was 1×1 in that baseline and full size in the fixed case.
Persistent 1×1 without a later event unverified. Real resize events
remain enabled. Restored the verified release APK for interactive use
without launching. The prior Gallery APK stays backed up.

2/2 editable Studio materials, 10 entities and 5 components revalidated.
See doorway-log.md and independent-split/audit.md for authoring, Play,
cross-device and motion checks. No authoring exceptions. Small desktop
edge slivers in both arms. No preset or target claims. Source checkpoint
m1-source.zip. Focused stock selection tests exposed stale reflection
after shader update (size-tests.log). Reviewed SPIR-V flag locations,
OR and bitcast, regenerated metadata for five PBR definitions and kept
the previous selection digest. All seven targeted packages passed on
retest in size-tests-fixed.log. Benchmark uses Studio-generated programs.

### M1 authorization · 2026-12-25 16:55:39 UTC

Owner authorized watchdog
investigation, resolution of the launch stall, M1 independent verification
and continuation in order. Goal active. M1 remains open. Preserve the prior
three attempts and stop on three further distinct unresolved attempts or one
hour without progress. Attempt 4 (1 after authorization) tests whether
simulation or native event handling continues without delivering a present
or callback. Use isolated Go overlays and the matched DoorwaySplit archive,
count update, poll, render, acquire, present and observation. Sample stacks
only when the observer stops advancing. No benchmark timings from watchdog.

16:57:56 UTC · Attempt 4 reproduced the stall on the second launch,
duo-dog/on-blue-measure-dog1. Watch 0/1/2 observed 22/27/31 completed
vkQueuePresent calls, identical poll and simulation counts, zero successful
frame callbacks. All stacks show swapchain reconstruction. Watch 0 in
readyFrameImpl sees a drawable extent mismatch. Watch 1 and 2 at overlay
gpu_device_vulkan.go:469 show VK_SUBOPTIMAL_KHR plus that mismatch.
device.log has NativeWindowResized before the input handler setup.
The startup loop can drain resize while sm->goWindow is still zero.
goProcessEventsCommon drops the unknown key. No initial extent is sent
when registration finishes. Attempt 5 tests sending the live native
extent immediately after registration, before Vulkan and the first frame.
Expect matching 1892×1344 without a later resize and consecutive launches
with 120 unique completed frames. Keep the original swapchain safety checks.

17:02:27 UTC · Attempt 5 uninstrumented release first seven cold launches
successful. APK duo-size/original-tour.apk SHA-256
3930f0774148c50d2fb91f3c6f15263ce6021dff8502e5169e911acf22a14ead,
same DoorwaySplit archive as the desktop build. Blue on 120/120 PNGs
and poses match the last working launch. See duo-size/timing.txt
for 120-frame native 1892×1344 warm pairs. Red off median/p95 interval
ms 40.793/41.411 and 40.930/41.558, on 72.182/73.433 and 72.331/73.274,
nested patch GPU 1.769/2.063 and 1.770/2.032. No timestamp drops.
Size1 off-red/on-blue not used for matched performance. Fresh release
motion replays still running. Isolated early resize regression builds
from depth/early.py and CPU/GPU test from depth/rays.py are ready.
Revalidate with tools/scgi-doorway/check.py. Watchdog is absent from
the release and measurement builds. Independent review in independent-size.

**Previous stop · 2026-12-25 16:41 UTC.** Owner direction
required before doing anything further, including independent work.
M1 open. The missing shadow is fixed. An intermittent Duo research player
stall reached three distinct attempts. Start 16:31:12, last narrowing
16:41 UTC. Reproduced twice on blue GI-on capture, then in red GI-off
measurement with a fresh PID, seven-second delay and cleared foreground.
No new prompt. Only the verified research app was stopped at 16:41:30.
All independent checks halted. No attempt reset, preset or target change.

1. Check whether changing floor tint prevents the launch. Blue GI off
   passed, blue GI on stalled twice before any saved frame. See
   `.cache/scgi/duo-split/blue-launch.log` and `blue-launchB.log`.
2. Check whether CPU patch preparation hangs before first present.
   Stack and present instrumentation in duo-watch completed all 120
   blue frames and sampled PNG encoding. No blocked stack obtained.
3. Check rapid relaunch and process lifetime. Verify prior PID exited
   and launcher focused, wait 7 s, use unchanged APK. Two blue releases
   matched the diagnostic 120/120. Both dark and first timing pair
   succeeded. The second GI-off measure stalled. PID 17710, thread
   17733, SCGI_START 16:40:13, focus 16:40:14, 31 CPU seconds by
   16:40:59, no files after 60 polls. See duo-split/off-red-repeat.log
   and off-red-repeat-final.log. This rules out a dependency on blue
   tint or active GI. The specific stall site is unknown.

Recommend authorizing bounded passive progress markers for NativeActivity
events, simulation, render, acquire, present and the post-render observer,
with a stack dump only after progress stops. Alternative is a targeted
Android system trace of the unchanged APK or native debugger sampling
during the stall. Await owner direction. No further runs.

**Preserved M1 evidence** under `.cache/scgi`. DoorwaySplit/build and
duo-split/original-tour.apk are the matched playable pair, hashes below.
See tools/scgi-doorway/README.md for reproduction. With the fresh APK
use the same research package only, unique Output per run, normal cache,
48 warmup and 120 measured frames. See desktop-fixed.mp4 and duo-fixed.mp4
(off left, on right, red above blue), motion.py, fixed-* and duo-split
captures, independent-split/audit.md. Both devices and six arms matched
camera motion. The wall follows the tint and goes black with GI or sun
off. The shaded floor remains nearly black, tiny outer desktop edge
slivers also appear in the off control. Independent desktop CPU/GPU
rays 472 hits/256 misses, max error 2.3841858e-7. Device diagnostic
duo-rays/original-tour.apk built via depth/rays.py but NOT run.
Independent motion checks passed on both. Repeat phone timings and
phone ray test remain unverified. No later milestone started.

Frame interval median/p95 ms in desktop-fixed-timing.txt, 1280×720
RTX off 0.501/0.569, on 0.697/0.746, nested patches 0.147/0.155.
Adreno 660 1892×1344 in duo-first-fixed-timing.txt, off 40.875/41.633,
on 72.249/73.534, nested patches 1.770/2.066. Both 120 sequences,
no drops. Whole-frame cost exceeds patch time substantially. These are
doorway results only. 48-bit phone timestamps, compute group max 1024,
storage 512 MiB range and push limit 128 bytes. No dedicated tuning.
Authoring 2/2 editable, 10 entities, 5 components. DoorwaySplit matches
the round-tripped Stage and graphs except regenerated surface programs.
See doorway-log.md, DoorwaySplit/before.json, after.json and verify.json.
Seven stock PBR SPIR-V variants were recompiled after proving the old
flags matched HEAD byte-for-byte, validated and DXIL regenerated after
the saved player build. See stock.py, split-tests.log, dxil.log and
stock-tests.log. Stock binaries were tested separately. Existing cooked
Studio programs require a shader refresh.

### Earlier authorized round · 2026-12-25 16:20 UTC

Owner authorized resuming with raw
Duo 2 shadow depth, resolving the shaded receiver, independent verification
and the remaining milestones in order. Milestone 1 remains open. Goal active.
The 16:13:44 stop and all three previous attempts are retained below.
In this owner-authorized round, compare frame 92 D16 attachments and light
matrices against the wall and floor on desktop and phone. Test whether the
depth map itself lacks the blocker. Use a separate build and keep the same
Stage and material graphs. Doorway baseline validation passed on host (2/2).
Same stop rule applies.

**16:25:45 UTC · attempt 4 (1 since consultation).** Raw D16 shows the
blocker. For wall (-.55,1.1,-2.5), cascade 1 on Adreno has 57290–57295
versus receiver 60399, cascade 2 gap 1685. Sunlit floor agrees within one
D16 step in cascade 1. Desktop wall gaps 3018 and 1557. See
`.cache/scgi/depth/analysis.txt`, `desktop-on-depth` and
`duo-depth2/on-red-still-fulld16`. Same archive, full redraw, still
frame 92. The first Android packaging omitted the Go overlay (confirmed
absent in the .so). Pass -overlay explicitly via depth/build.py with
KAIJU_DEPTH_OVERLAY=absolute depth/overlay.json, PYTHONPATH pointing to
tools/gi-production/android. Diagnostic APK d37b1b3a4db5c94a5f194af82d434797cfe2b53f39009e9dbcade6e1a72f9a16.
Attempt 5 tests whether the opaque fragment shader sees a fallback or
inconsistent depth through its descriptors. Encode sampler size, actual
depth comparisons and cascade selection as bands in an isolated Studio
rebuild. Expect desktop and phone to agree on blocked samples if binding
works. Two attempts remain including this one.

**16:28:19 UTC · attempt 5 (2 since consultation).** All three texture
sizes and raw comparisons agree in the fragment. Fixed calls to
sampleCascade with layer 1 and 2 both report shadow on both devices.
The dynamic directShadowCalculation returns lit on Duo and shaded on RTX.
At y=44% read bands 7,8,9,11 at x=912+4*i+2 on Duo or 624+4*i+2 on RTX.
Duo RGB flags 110,011,110,111 vs desktop 111,111,111,110. See
`desktop-on-probe/042.png`, `duo-probe/on-red-still-fullprobe/042.png`
and isolated probe/src editor content. Studio before/after 2/2. APK
1e7681e54b107564138892af80482fc652a08be62047dd9ef807e96e1758560a.
Attempt 6 (last this round) tests explicit split comparisons and
constant cascade indices, preserving PCF and crossfades. Expect shaded
wall, red bounce and lit floor at the same pose. Stop if unresolved.

**16:30:10 UTC · attempt 6 resolved the missing Duo wall shadow.**
Explicit split/projection/sampler pairs in kaiju.glsl retain the filters
and adjacent-layer blend. Frame 92, x center y=.44 now 141/5/2 and
floor y=.97 234/60/43 on BOTH devices. See desktop-on-split and
duo-split/on-red-still-fullsplit. Runnable .cache/scgi/DoorwaySplit/build
and duo-split/original-tour.apk SHA-256 e079a2a25f132784074e57f5877ef19644ce7a5dd806524f3b7822481b494370,
matching game.dat d41d9e62c1fa35a706f7cf2c00c4e7ffcf6ebf0639a4a526bd1aa3c88e481e06.
DoorwaySplit/before.json and after.json 2/2 valid. Replaying 4 motion
arms, ordinary shadow cache and two warm timing pairs on Duo. Independent
review in independent-split. M1 still open. Six lifetime attempts across
two authorized rounds, no further attempts on this issue if it recurs
in the matched runs without consulting the owner.

**16:33 UTC.** Independent desktop all 480 PNGs match pre-fix exactly.
Normal cache on Duo, red/disabled receiver match, 120 frames each.
New issue since 16:31:12, on-blue-capture-split started and never wrote
a frame through 16:32:59. Research PID 13747 used 71 seconds on launch
thread, no logged error after focus at 16:31:13, battery 87% 34 C. See
duo-split/blue-launch.log. Test whether blue Stage tint prevents a normal
launch, using GI off then same APK on with fresh output and process.
Exclude the incomplete run. No shadow failure seen after fix.

16:35:31 UTC · Blue stall attempt 1, blue tint itself. GI-off blue
produced all 120 frames. The otherwise matched GI-on launch again had
no frame after over 90 seconds (blue-launchB.log). Closed the verified
research app. Material change alone is insufficient. Attempt 2 checks
whether CPU GI capture/preparation is stuck before first present. Take
five Go stack samples 5 s apart and log completed frame numbers in a
diagnostic APK with the same archive via depth/watch.py. Expected
repeated capture stacks or evidence of progress through first present.

16:36:16 UTC · Attempt 2, the same blue capture completed 120 frames
in duo-watch/on-blue-capture-diag with diagnostic logging and sampling,
first sampled stack in savePNG, wall 2/5/141, ordinary shadow cache.
No deterministic hang in the instrumented code. Cannot infer the cause
of the two prior stalls. Attempt 3 checks whether rapid successive
launches prevented the uninstrumented blue run. Verify PID exit,
wait for launcher, run the unchanged release APK blue twice with a
settled process boundary. Stop on any recurrence. No timing claims from
the diagnostic build.

16:38:15 UTC · Attempt 3 reproduced blue GI on twice in the unchanged
release APK. Both on-blue-capture-settle1 and settle2 matched every
frame including PNG bytes and pose with the diagnostic capture. The
capture blocker is resolved using process isolation. Root cause of the
earlier timeouts remains unknown. Retain the process checks, 7 s gap
and stop if this recurs. Running both sun-off arms and two timing pairs.

The Duo 2 shaded receiver problem reached three distinct attempts since
16:05:36. Attempt 3 returned RGB 229/222/222 and exactly the same SHA-256
as attempts 1 and 2 with GI enabled. See
`.cache/scgi/duo-c/on-red-still-full/042.png` and its report.json.
The explicit reads ruled out a gather-only fault. Work stopped for direction.
The diagnostic research APK is installed and closed. The original
desktop player, matching first APK and prior Gallery APK are retained.
Recommend owner authorization to inspect raw cascade depth and projected
wall coordinates at the matching frame. An alternative is a Vulkan frame
capture to inspect the depth attachments, descriptor bindings and draw
state. No change to targets or acceptance.

## Standing instruction after every context reset

Read the [mission](MISSION.md), [seven milestones](ROADMAP.md),
[checks](ACCEPTANCE.md), [stop rule](RESEARCH_PROTOCOL.md#recover-from-a-failed-check)
and [handoff procedure](CONTINUATION.md). Use this section for the current
state. The previous GI program is retired. Its plans, retry instructions,
benchmarks and deadlines have no authority here.

## Active integration

2026-12-25 15:55 UTC · Starting from 97b344bfba79c with the approved
working-tree documentation. Retain a separate rawsrc control executable
`kaiju-scgi-control.exe` and use a fresh editable doorway project under
`.cache/scgi`. No failed hypotheses yet. No new build verified.

Check one world grid of surface patches, software tinybvh traversal in
Vulkan compute, sun visibility, temporal accumulation and opaque diffuse
shading. Compare fixed interior rays to CPU hits and misses, IDs and
distances. Replay identical camera motion with GI on and fully off.
Expect a directly lit floor and a shaded white wall that follows red and
blue floor edits and loses the tint with GI or sun disabled. Record costs
and motion from first light. Repeat on physical Duo 2 immediately after
desktop works. Authoring and independent reproduction remain open.

### M1 evidence · 2026-12-25 16:04 UTC

Control editor SHA-256 af16763fbb86380667d66fe7f046ecf7722a96e7d803407f42d71954ff0d8fc7.
Local evidence root `.cache/scgi`. The sandbox denied the R: Go cache
and a project rename. Both succeeded on the host with the same inputs.
See `doorway-log.md` for the build and authoring ledger. The first control
was black at 16:00:38. Atmosphere overrode the sun at zero sky strength.
Enabling Stage sun at 16:01:19 restored direct light on attempt 2.
Control in `direct-control`, frame in `stage-red/042.png`.

The first desktop bounce runs from `FirstBounce/build/game.exe` with
`game.dat` in the same working directory. Use SCGI_MODE=on or off,
SCGI_VARIANT=red, blue or dark, SCGI_ACTION=still, capture or measure,
SCGI_OUTPUT set to a new absolute directory. See `patch-red/042.png`
and report.json. RTX 4080 SUPER, 1280×720, 96 faces, 7,004 patches,
0.2 units, four cosine rays per frame, 330,244 buffer bytes including
3,300 BVH bytes. Red tint visible. Dedicated optimization has not begun.
Run `go test -count=1 -v ./rendering/gi/patches` in src with CGO_ENABLED=0
and KAIJU_TEST_VULKAN=1. Both initial and independent runs matched 472
hits and 256 misses, max distance error 2.3841858e-7. See patches-test.log
and independent/patches.log. Initial timer granularity and end-of-run
report omit cold build cost. Measure it separately.

ADB works on host. Duo 2 charging at 86%, launcher focused, existing
research APK backed up as gallery-26.apk with the recorded hash.
Installed `duo-m1/original-tour.apk` (SHA-256 5a9f796a7a096a157a2d039e1d5f9b1050cc409f7b67e8a40027a9370d337f5b)
only into org.kaiju.afterlight.research. Archive matches desktop.
Independent desktop captures in independent/capture-* verify the matched
120-frame route with red, blue, no sun and GI disabled. See results.txt.
Live and disk validation passed with 2/2 Studio materials and 10 entities.

Initial 120 completed frames, 48 warm-up. Median/p95 intervals in ms
on desktop off 0.193/0.245, on 0.328/0.374, nested GPU patch 0.145/0.154.
Duo 2 at native 1892×1344 off 30.793/31.183, on 60.393/61.546, nested
GPU patch 1.766/2.071. Adreno 660 supports compute and 48-bit timestamps.
See desktop-*-a and duo-m1/*-measure-a. These are doorway runs only.

**Open phone issue, 16:05:36 UTC.** White back wall in duo-m1/on-red-still-a
despite red inner jambs. Attempt 1 tested whether GI or direct lighting
caused this. At 16:06:55 GI off still showed RGB 222/222/222 on the wall,
versus 229/222/222 with GI. Same stage settings and sun, no Android override.
The direct pass leaves this receiver illuminated.

Attempt 2 at 16:09:34 forced full shadow redraw with Cache=false. Three
full cascades and 3,072 updated pages appear in duo-b/on-red-still-full/report.json.
The image hash stayed 4da151677f99ce9141adc9f9878a2badf744179d71587becd2ba3da6b70265e1.
This rules out stale cache reuse. The instrumented build reports cold BVH
0.210 ms and cold preparation 38.59 ms on Duo, 0.099 and 3.00 ms on
desktop (desktop-on-b). The scratch estimate counts serialized words,
faces and material inputs only, excluding temporary builder storage and
shared mesh and texture data. The first APK and the instrumented duo-b
APK are retained. No timing applies to Bistro or to a preset.

Attempt 3 prepared at 16:11 UTC. In an isolated rawsrc editor under
`.cache/scgi/explicit`, replace textureGather with four explicit D16
texelFetch reads per footprint. Reopen and save both Studio graphs in
DoorwayFetch. Validation 2/2 before and after. SPIR-V in each graph changed
from six gathers and one fetch to zero gathers and 25 fetches. Expect a
shaded receiver if gather caused the missing depth. Compare the same
frame with full redraw in duo-b and duo-c. Stop all work and consult
the owner immediately if it remains lit.

At 16:13 UTC the explicit-fetch desktop check retained RGB 138/5/2 at
the wall center (desktop-fetch/042.png). Compare APK SHA-256
55222c176f51cf855ebb7e6b777d2a2c12e4461b596756bfadcb647e57e2ba34,
archive 71925909fd8b4d11320e387ddc4f38ee059e8913910e3259968440035f5bd2af.
Preserve desktop-motion.mp4 and duo-motion.mp4 under .cache/scgi,
left to right off/red/blue. Duo-b full redraw captured all 120 poses
in four arms. The center wall averaged 222/222/222 off, 229/222/222 red,
222/222/229 blue and black with sun off. GI off kept the red floor.
See phone-motion.txt. Full redraw warm interval median/p95 ms off
31.665/32.205, on 61.203/62.055, nested patch GPU 1.183/1.244.
The inspector, Play and graph round trips are in doorway-log.md.
Existing material programs need a shader refresh to use the patch reader.
Prior apps, controls and historical data remain separate.

Use full Bistro on desktop and an editable subsection on mobile. Keep the
local Bistro assets outside Git. Keep the user's installed apps and device
prompts intact. See the device notes below for earlier test restrictions.

---

# Historical research only

These records preserve the last comparison and device state for
reproduction. The old work orders are withdrawn. The last
[Nocturne comparison](p1/transfer.md#exact-raster-origins) failed quality and cost.

## Closed comparison · exact raster origins

P1 Codex 83cea91f8 plus workspace. Compacted front hits still lose a lit path and even dense spatial taps overlight a slit by 14.62×. Test original opaque raster winners as receiver points. Trace paired current lamp and cosine proposals per covered pixel against the complete world with material evaluation and both segment checks. Reconstruct only on guarded same-face neighbors in this frame. Independent challenge favors testing true origins and warns of isolated support. No transfer table or previous lighting. Preserve 17, 512, strata 117a4019, freshfix, polar, centre2, 26 and second1.

RTX 4080 SUPER Nocturne 14 placements in a disposable copy with e804b857, [Windows comparison](../../../tools/gi-production/PLAY.md#windows-compressed-packets), option 3 with base visible, original 1280×720. Require exact off, 327 lit and 36 blackout, first change, restoration, repeat, no fallback, seven public views including 181 and 213/214 with no positive loss, ≤15% NMAE, 95–105% brightness, hidden red, motion and idle. Stop for support loss, unstable light, bad publication or excessive cost, one engineering day or two rounds maximum. Keep all other qualification open.

RTX total +1/1.5/0.1 ms, 128 MB. Up to 1.84M proposals, 5.53M total rays vs 3.71M primary plus shadows in fresh +1.345 GPU. Demand and display alone previously +0.239, leave 0.761 for paths and filter. 3.69 MB each raster ID and depth, 7.37 display, 14.75 scratch plus world data, acceleration, 3.15 shadow cube, temporary and retirement. Price the real whole even on a miss. Duo 2 +3/5/0.3 ms, 32 MB. Extra raster alone previously +118.83, these planes consume almost all memory. Windows quality diagnostic only. No phone rays or dependency on hardware queries. Hold device trials pending verified charge recovery.

## Evidence and controls

The [results](p1/transfer.md), [paired video](p1/transfer.mp4), [earlier plans](p1/transfer-plans.md) and [debt](ENGINEERING_DEBT.md) retain the prior limits. Matched stationary reuse on the live Gallery transfer1 player passed short cost screens on both devices and preserved all 2,056 images. The fixed-camera lamp check redrew all four edits with zero stale samples. Live Gallery and disk checks passed in the disposable copy. Keep the original [second1](p1/secondary.md) and six rejected reader controls intact.

## Machine and device

- Use only `org.kaiju.afterlight.research` with `$env:AFTERLIGHT_SIDE_BY_SIDE='1'`. Brent cleared the earlier Play Protect review. Recheck focus, installed hash and any new review before installs or launches. Never bypass a prompt. Original app untouched. Installed Gallery 26, CPU receiver demand, depth, stationary reuse and mirrored constant texels, SHA-256 a307d74dcce8e55ae075e408bdbe4eaff5a42acec663c8bfbc0a092aa34c68c9. The [R8 control](p1/surface-cache.md#cache6q) has not been restored. Exclude the interrupted earlier timing block. Avoid the prior 32-direction live Nocturne GPU tracing workload while device loss remains unresolved. One timing job per device.
- Keep Go at `R:\Temp\gocache`. Use `go clean -cache` only when full. Bistro stays local on Windows, outside Git. Use the editable streamed district on Duo 2. Keep Unreal 5.9 on Windows due to the stock Adreno 660 profile restriction. No Unreal Android install or override. Compare Unity and Kaiju on Duo 2.

See the [qualification ledger](p1/qualification.md), [debt](ENGINEERING_DEBT.md), [budget](BUDGET.md) and [earlier trials and commands](P1_TRIAL_HISTORY.md).

[Architecture notes](ARCHITECTURE.md), [implementation records](IMPLEMENTATION_STATUS.md),
[benchmark recipes](BENCHMARKS.md), the [cost model](BUDGET.md) and the
[previous player guide](../../../tools/gi-production/PLAY.md) describe earlier
research. Keep all original results, controls and limitations.
