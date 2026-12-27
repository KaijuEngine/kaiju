# Low patch accounting on Bistro Shared

Milestone 6 profiling, 2026-12-26 UTC. The owner asked why Kaiju
reports 46k when Unity reported 16k. **Kaiju populates four volumes
from scene triangles and updates every resident site.** On this route
the materials usually need a small subset. Keep full-scene donors,
history and the original quality settings. Mobile renderer verification
remains ahead of GI changes. These are measurements of the current
method. No new budget, tuning result or acceptance claim.

## What is counted

[Nielsen's GPC slides, page 94](https://static.graphicsprogrammingconference.com/public/2026/talks/scaling-realtime-global-illumination-across-every-device/nielsen-scaling-realtime-global-illumination-across-every-device.pdf#page=94)
profile Atrio, 4.5 million triangles, bounce allocation enabled,
roughly 16k patches spawned depending on configuration. The profile
excludes BVH updates. This is a different scene from the phone demo.
Pages 30–33, 71 and 90 distinguish sparse physical allocation driven
by demand, eventual reuse of inactive storage, ranked extra demand
from bouncing, and separate per-patch and screen operations. A single
configuration's spawned population cannot tell us the pool capacity,
the visible subset or the same-route cost on Kaiju.

Kaiju Shared Low uses around 1.016 million faces, native 1920×1080
red route, 48 warmup frames then 456 measured steps, 19 phases × 24.
The physical Duo 2 reports are renderer4. The RTX 4080 SUPER replay
uses bounded storage and the paired tinybvh software path. No hardware
ray queries, recursive feedback, far probe or denoising taps. This is
first-bounce Low only. Do not extrapolate the independence of receiver
sites to Medium or recursive GI.

- [Cascade construction](../../../src/rendering/gi/patches/cascades.go)
  reserves 4 × 32³ × 6 = 786,432 virtual cell/orientation entries,
  3,145,728 bytes. Zero is empty. A clipped triangle fragment competes
  for one representative in its cell and signed dominant direction.
  The coarser grids omit their inner 14³ cells, leaving an overlap
  band for reconstruction. The peak 46,244 occupied entries have
  1,849,760 bytes of 10-word records. The packed GPU allocation
  (128,123,360 bytes peak on Duo) also holds the BVH, triangles,
  material data and other tables. A reduction in dispatch count
  does not by itself reclaim the allocation.
- [Dispatch](../../../src/rendering/surface_patches_vulkan.go)
  and the [paired shader](../../../src/rendering/gi/patches/bounce.comp)
  use 32 sites per 64 lanes, two hemisphere rays per site on every
  frame. 648,712 groups include 17,336 inactive lanes total. All
  20,750,116 resident site-frames update history. This makes
  41,500,232 bounce rays before shadow tests.
- [Reconstruction](../../../src/editor/editor_embedded_content/editor_content/renderer/src/surface_gi.glsl)
  tries the finest usable level, accepting positive trilinear weights
  after material normal and plane checks. A resident point can be
  outside the camera while its interpolation footprint covers a pixel.
  An offscreen donor is a separate concept. Low traces the full scene
  and evaluates the hit material directly, without requesting a second
  receiver patch on the hit surface.

## Receiver demand

Per-frame distribution on the RTX replica. All matched phone, AMD and
RTX reference reports agree on settings, raster, indexed poses, edit
state, faces, lights, centres, residents, groups and history copies.

| Sites per frame | Min | Mean | Median | p95 | Max |
| --- | ---: | ---: | ---: | ---: | ---: |
| Resident and updated | 38,734 | 45,505 | 46,124 | 46,166 | 46,244 |
| Accepted by any instrumented fragment | 2,476 | 3,899 | 3,335.5 | 7,407.5 | 8,874 |
| Accepted at nearest depth | 1,137 | 1,901 | 1,518 | 3,730.25 | 5,192 |
| Nonzero site and nearest lit result | 757 | 1,510 | 1,196.5 | 3,057 | 4,245 |
| Current or later nearest demand through history | 1,208 | 2,623 | 1,655 | 8,056.25 | 9,400 |

| Pitch | Mean residents | All accepted | Nearest accepted | Overlap band | Nearest in band |
| --- | ---: | ---: | ---: | ---: | ---: |
| 0.25 m | 18,607 | 2,195 | 1,210 | 0 | 0 |
| 0.5 m | 11,933 | 1,099 | 484 | 1,500 | 32 |
| 1 m | 8,892 | 480 | 182 | 671 | 31 |
| 2 m | 6,073 | 125 | 24 | 826 | 4 |

At indices 216 and 244 the two peak populations supplied 1,367 and
1,491 nearest-demand sites. Frame 0 had fewer residents and the
highest immediate demand, 5,192. The four walking phases averaged
3,349 nearest sites vs 1,515 during subsequent edit phases. Overlap
averaged 2,996 coarse representatives inside a finer volume. These
are not necessarily duplicates. 30,480 nearest site-frames came
from the overlap. Even the coarsest level contributes.

The fragment probe logs accepted IDs after alpha testing for both
emitted graph shapes and reduces to minimum depth per pixel, retaining
ties. It counted 944,201,959 covered pixel-frames and 401,623 extra
tied fragments. Of 1,778,133 accepted site-frames, 911,400 were used
only behind recorded minima. Instrumentation can change early depth
rejection. Uninstrumented occluders, depth precision, ties, composition
and display rounding limit this estimate. Neither a positive tap nor
a nonzero bounced value guarantees an observable final pixel change.

## History and offscreen light

19,108,365 updates advanced existing history, 1,641,751 were cold.
35 frames reset all sites. Four camera grid changes at 18, 42, 55 and
65 copied 35,004, 36,785, 37,313 and 40,797 records by exact level,
position and normal. Every copy still traced both rays. Tracking
nearest demand backwards through actual ages and surviving keys gives
1,196,074 site-frames with an observed current or later use. This
hindsight count cannot predict the next camera turn, includes black
and low-weight taps, and ends at frame 455.

- Point-only frustum culling would miss 107,969 nearest site-frames.
  An offline test expands each virtual cell centre by one pitch in
  every axis plus 0.1 mm, using six Vulkan clip planes. It excludes
  17,615,586 updates (84.9%) with zero observed same-frame nearest
  misses. The retained set averaged 6,874 sites, peaking at 16,225.
  Its proximity to 16k is incidental.
- **107,976 excluded updates still fed later nearest demand** across
  104 frames, 107,965 during the walk. The two similar numbers above
  describe different populations. Discarding history on this basis
  risks a cold reveal. The 54,631,641 shadow rays associated with
  excluded updates are also not a demonstrated saving.
- A separate compute replay recorded 36,341,822 triangle hits and
  65,748,504 software shadow traversals in addition to the bounce
  rays. At sites with nearest demand, 482,082 of 911,519 positive
  returns (52.9%) came from hit points outside the camera frustum
  at trace time. 373,555 nearest site-frames had such a return.
  These are counts, not relative brightness or perceptual weight.
  Occluded donors inside the frustum are not counted as outside.
  The full triangle scene must remain available to bounce and
  visibility rays.

## Measured cost

Each pair below is uninstrumented. GPU patch duration nests in opaque.
The desktop overlays reproduce mobile settings, not phone hardware.

| Device | Mean patches ms | Mean GPU ms |
| --- | ---: | ---: |
| Duo 2 Adreno 660 | 844.056 / 843.370 | 1,054.518 / 1,053.859 |
| Integrated Radeon | 363.016 / 363.121 | 432.572 / 432.575 |
| RTX 4080 SUPER | 5.657 / 5.792 | 7.350 / 7.677 |

In phases baseline, lamp and restoreLamp the same 46,124 residents
and 1,016,487 faces were present. Compare steps 1–23 of each phase
to omit the change frame. Four, five and four lights resulted in
144,867 / 192,365 / 144,867 shadow rays per frame on the RTX probe.
Duo patch time was 850.26 / 1,027.56 / 850.67 ms and
850.75 / 1,031.52 / 848.99 ms on repeat. Radeon went from about
368 to 428 ms and back. This isolates a light-dependent cost at
fixed site count. The RTX ray observations do not measure exact
Adreno ray counts or assign a constant time to each ray. No speedup
or reduced-quality variant is claimed.

## Verification and next test

The bounded RTX control and compute probe match the original A
image ledger on all 456 indices. The material probe differs across
456 frames by 3,132 pixels total, at most 16 per frame and one RGB
code, unchanged alpha. Both probes agree bit-for-bit on every
10-word site record and view/projection matrix. Keep material demand
diagnostic. Independent verification rederived the counts and history
forwards and checked projected corners and hit classifications.
Shared saved validation before and after passed 140/140 editable
materials, 1,174 entities, 24 components, no issues. No authored
asset or behavior changed. See [mobile renderer](DUO_RENDERER.md)
for device and quality gates. Prior Studio edits, component inspector
and Play evidence remain in `.cache/scgi/ReviewQuality/status.md`.

After the mobile renderer gate, test a stable-ID receiver schedule
first. Preserve full-scene donors, angular sequence, temporal age,
and copied histories. Include interpolation margins and account
for newly revealed history under camera motion, disocclusion and
edits. Keep the unmodified control. Compare isolated full native
Shared sequences including offscreen bounce, lamp, sun, door,
insertion, removal, replacement and debris. Measure uncaptured
timings, memory and quality independently. Do not impose a 16k cap
or use future camera data in the implementation.

## Reproduction and retained evidence

From the repository root, use the existing renderer8 bounded desktop
A overlay (renderer6 shader, no experimental four-light change) and
Studio emits in the local SCGI cache. Use a fresh output directory on
a scratch drive with room for the raw records, controls and captures.
Use the same Shared game archive next to the players. These are
Windows desktop diagnostics only. Never deploy the large logging
allocations to the phone.

```powershell
$c = "$PWD\.cache\scgi"
$p = "$c\QualityShared"
$r = "$c\renderer8"
# Set $work to a fresh absolute scratch path.
New-Item -ItemType Directory "$work\build" | Out-Null
Copy-Item "$p\build\game.dat" "$work\build\game.dat"
python -B tools/scgi-quality/patch_demand.py "$r/bounded/A.json" "$c/renderer8-src/emit" "$work/overlay"
if ($LASTEXITCODE) { throw "probe generation" }
$env:CGO_ENABLED = '0'
$env:SCGI_ACTION = 'capture'
$env:SCGI_MODE = 'on'
$env:SCGI_VARIANT = 'red'
$env:SCGI_FULL_SHADOWS = '0'
$env:KAIJU_STATIC_SPLIT = '0'
foreach ($name in 'control','probe','donor') {
    Push-Location "$p/src"
    go build -overlay="$work/overlay/$name.json" -o "$work/build/$name.exe" .
    Pop-Location
    if ($LASTEXITCODE) { throw "build $name" }
    $env:SCGI_OUTPUT = "$work/$name"
    New-Item -ItemType Directory $env:SCGI_OUTPUT | Out-Null
    $task = Start-Process -FilePath "$work/build/$name.exe" -WorkingDirectory "$work/build" -WindowStyle Hidden -PassThru -Wait
    if ($task.ExitCode -ne 0) { throw "capture $name" }
}
$env:OPENBLAS_NUM_THREADS = '1'
python -B tools/scgi-quality/patch_account.py "$work/probe" "$work/demand-rays.csv" "$work/control/report.json" "$r/bounded/on-A/report.json" "$c/renderer4/on-red-measure-renderer4/report.json" "$c/renderer4/on-red-measure-renderer4w/report.json" --donors "$work/donor"
```

Actual evidence under `D:/KaijuSCGI-Scratch-261226-1615/accounting`
includes the source talk PDF, `build`, `probe03` overlays,
`route02` material probe, `donor03` ray probe and `control03` original
control. The probe02 and probe03 material overlay sources match.
Control02 also enabled the fragment-store device feature. Control03
removes it. Both controls and donor03 match the bounded A ledger
SHA-256 `8d525a15fd77c391be70467c729ec6a7502e75401a55c3c8b20430978f45d7ac`.
The first five route01 records retained from a slow uncached readback
match route02 exactly. The material probe adds 448 MiB plus a counter,
the ray probe 4 MiB, and both wait for idle to read coherent memory.
Their timing and allocation numbers must not be used for performance.

Local summaries in `.cache/scgi/renderer8` include `demand-rays.csv`
and `demand-pixels.csv`. The latter compares decoded control02 and
route02 RGBA against both ledgers using `accpix.py`. Independent
review in `.cache/scgi/independent-renderer8/patch-audit.md` also
confirmed stepwise equality of baseline and restored ray records
and exactly 1,140,037 additional shadow tests over all 24 lamp
steps. 369,339 ray returns changed, including 22,900 at nearest
demand. Timed inputs are the two renderer4 phone reports above,
`renderer8/bounded/measure-A{1,2}` and scratch
`RadeonImages/Availability/on-measure-A{1,2}`. Validation reports
are `.cache/scgi/patch-account-{before,after}.json`. No local game
assets, binary records or device data belong in Git.
