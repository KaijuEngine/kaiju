# Split transport and display

[Mission](../MISSION.md) · [Roadmap](../ROADMAP.md) · [Previous decision](fixed-layer.md) · [Acceptance](../ACCEPTANCE.md)

Can a stable representation for hidden energy be paired with visible receiver reconstruction on real surfaces at mobile cost? Base f9a7faf86. Keep E26 indexed, E27 fine and fixed surface as controls. Hold E28.

## Predeclared qualification

Apply all [fixed gates](fixed-layer.md#contract-and-log) together. No reference paths in training. Isolate first and later terms separately using an independent visible intervention. Require 95–105% brightness on each aggregate term per settled Nocturne view and report spatial errors for both. Retain 15% total absolute error and 95–105% brightness on the unseen room and a new complex curved scene after disocclusion and relocation. Require measurable positive hidden contribution, first-frame reaction, recovery in four and zero sealed leaks. Report coverage on camera cuts and convergence separately from bias. Report every ray, retained, build and per-frame cost moved into display. Verify actual moving-light frames via offscreen Vulkan on both devices. The 3 ms complete-frame mobile aspiration includes synchronization. Test the CPU gate independently. No promotion on a partial win.

## Investigation log

- Coordinator starts indexed, fine and surface controls using the fixed driver on both devices. Connected investigator owns mesh adjacency and area transfer. World investigator owns an independent world-space representation. Verification investigator owns a blind curved scene with a paired hidden donor. Coordinator owns visible reconstruction, GPU trials, combination and reporting. Use four Go workers and one timer per device. Preserve unrelated tools/content_tools.
- The new 6,170-triangle held-out scene measures the contribution of a hidden wall by repeating with a black material. Desktop mesh and dense mesh recover 99.23% and 98.33%. On Nocturne dense mesh nevertheless produces 229.7% reverse brightness with only five misses. On Bullion, a receiver/donor substitution check implicates mismatched normals. Add stratification by face orientation. World HQ gives 30.32% primary error. Reconstructing both terms at actual visible hits reduces that to 10.19%, with a remaining deficit in later bounces.
- Stratifying oriented facets and allocating by projected coverage reduces dense mesh desktop reverse error from 149.03% to 25.36%. The offline visible intervention gives 7.63–15.27% across views, near enough to justify an independent sensitivity check. It still misses the later brightness guard. Vulkan now traces shadows through a threaded BVH, runs the five-order graph, and reconstructs 1280 × 720 offscreen images. Screen rows require 460,800 paths per view, so compare a view-independent barycentric atlas that consumes no new secondary rays during camera motion.
- Both CPU trials have now been repeated. Fast mesh is close to the 1.5 ms Android threshold at 1.521/1.562 ms but has 80% primary error. The 8,192-walk reference confirms visible reconstruction can recover total energy with 4,096 accurate taps. Later terms still miss their guard. The first 8-pixel screen test aligns with reference centers. The offset trial removes this advantage (17.29% → 20.53% desktop primary). Desktop profiling motivated a new execution strategy sharing one graph row across a 64-lane workgroup. Strata improves from 1.565 ms to .956 ms at matching quality.
- Final paired trials and regressions completed. The GPU acceleration helped but all paths remain disqualified. Shift the research question to compact multi-bounce response and the real mobile display budget.

## Decision and scope

**Hold promotion and E28.** Preserve the separation between persistent energy and visible receivers, the orientation tests and the GPU controls. Replacing exact first intersections by representative sites, reusing one value across multiple surface orientations, and rebuilding a sampled visibility row for each screen tile all have measurable costs. Neither independent architecture nor the combinations satisfy the gates. The limiting evidence is the gap between the high-sample intervention and realizable display costs, plus the independent energy failure. No production defaults changed.

### New operators

All code lives in [meshgi](../../../../src/integration_testing/gilab/meshgi). The [previous solver](fixed-layer.md) remains available. Both new designs expose arbitrary-hit diffuse radiance, including receiver albedo once and source power once. Components returns orders one, two through five, and one through four. Escapes and unrepresented connections contribute zero. The screen or a geometry revision invalidates the operator. No external bake. TinyBVH supplies its existing SIMD kernels. The CPU recurrence uses packed integer channel sums. No new assembly was required.

- **Mesh** uses oriented connected components and a hierarchy of position and normal cuts. It allocates by surface area and source-path samples. The fast variant has 1,536 receiver rows of 128 taps. Dense uses 10,240 rows of 512 taps and four direct sites per row. Visibility and area are sampled, with no mathematical guarantee of exact reciprocity after grouping.
- **World** clusters path endpoints in position and normal space. Substituting a donor requires visibility to a point along the original clear segment. CPU lookup blends up to six eligible neighbors. Fast uses 1,728 sites, 128 first and 48 later taps. It alternates half the shadow checks on smooth translations and refreshes on stop. Dense uses 10,240 sites and 256/64 taps with full evaluation.
- **Strata** addresses the measured curved-surface failure. It adds oriented face witnesses, source and distributed probes, and bounded area sampling for unseen surfaces. Up to 12,288 rows of 352 taps with four direct sites each. A separate GPU compact control uses 4,096 rows and 128 taps.

### CPU qualification

Ryzen 5950X, Windows 10.0.26100 amd64 and Samsung SM-F936U1 Android 16 arm64, Go 1.27.5, four workers. Mesh fixture Nocturne with 36,308 triangles, 14 instances and 6,101,560 geometry bytes. Matched E27 trajectories, 32 warm updates including first, three 120-update trials per phase. Times in ms are medians of run means or medians of nearest-rank run p95. Cold starts from a loaded scene. Stop is the first stopped update. Retained MB are decimal. Steady lookup time is separate. Extremely short Windows CPU spans can round to zero.

| Candidate | Desktop lamp | Phone lamp | Phone p95 | Phone stop | Phone cold | Phone lookup ns | MB |
|---|---:|---:|---:|---:|---:|---:|---:|
| Indexed | 1.848 | 6.917 | 8.436 | 5.363 | 33 | 683 | 14.03 |
| Fine | 2.667 | 12.722 | 17.921 | 20.643 | 5180 | 1049 | 10.96 |
| Surface | 8.265 | 21.141 | 24.483 | .0051 | 6640 | 536 | 13.05 |
| Mesh | .503 | 1.521 | 1.752 | .0012 | 317 | 74 | .95 |
| Mesh HQ | 9.790 | 24.310 | 25.150 | .0018 | 4354 | 136 | 16.35 |
| World | .380 | 2.169 | 4.048 | 7.050 | 480 | 15382 | .70 |
| World HQ | 2.382 | 7.077 | 7.678 | .0021 | 4709 | 17035 | 6.77 |
| Strata | 12.898 | 32.912 | 34.863 | .0049 | 4154 | 255 | 15.63 |

[Desktop](split-desktop.csv) and [Android](split-android.csv) include p99, maximum, allocations, first and later brightness ranges, jumps, misses and failed checks. The [repeat](split-repeat27.csv) reran world, mesh, indexed in that order, then reversed within the driver. Android moving times were 1.543, 1.562 and 7.227 ms. The mesh result is too close to infer a dependable speed margin. Its quality gap alone disqualifies it. World CPU lookup checks are prohibitive at image resolution. Fast world also spends 7.05 ms on the first stopped frame.

**Timing and storage gates.** Every new CPU variant passed 0.2 ms idle, measured at .0007–.0033 ms on Android. All missed 1.5 ms moving. Mesh HQ exceeded 16,000,000 bytes. All new modes eliminated recurring hemisphere traces and lamp emission against 354.43 hemisphere traces per Indexed update. They still evaluate 864–49,152 direct candidates per moving frame. Count those shadow queries separately. Strata used 4,468,475 hemisphere samples through warmup versus 541,947 for Indexed, plus 36,864 initial lamp and 110,592 distributed launch probes. It would take 11,079 moving frames to recoup the extra hemisphere rays and it never repays time. Mesh and World fast already save time and hemisphere count after 32 warm updates. Neither improves time to accurate lighting. Maximum initial cumulative Go allocation reached 64.61 MB for Strata, including retained data. Peak resident memory remains unmeasured.

### Quality and isolation

Normalized absolute indirect luminance error in percent, black for missing samples. Independent 32 × 18 offset grid with 1,024 five-bounce walks per hit. Desktop primary, side, high, oblique, reverse, eight-step mean lamp sweep and maximum settled blind-scene errors. No single result earns a pass.

| Candidate | Primary | Side | High | Oblique | Reverse | Sweep | Blind worst |
|---|---:|---:|---:|---:|---:|---:|---:|
| Indexed | 30.57 | 39.83 | 28.90 | 31.65 | 58.20 | 46.14 | 16.88 |
| Fine | 14.39 | 25.63 | 12.61 | 21.50 | 41.14 | 17.93 | 5.45 |
| Surface | 27.54 | 35.78 | 16.93 | 23.64 | 25.38 | 28.66 | 4.64 |
| Mesh | 80.20 | 131.15 | 282.69 | 279.71 | 172.77 | 98.57 | 17.47 |
| Mesh HQ | 34.51 | 44.98 | 42.14 | 82.68 | 149.03 | 39.09 | 6.56 |
| World | 44.45 | 50.28 | 53.00 | 61.77 | 74.57 | 48.00 | 7.76 |
| World HQ | 30.32 | 37.25 | 22.42 | 40.05 | 58.06 | 32.66 | 4.25 |
| Strata | 28.21 | 37.59 | 21.60 | 31.64 | 25.36 | 30.11 | 4.26 |

- **Coverage and orientation.** Mesh HQ misses five of 452 reverse probes yet predicts 229.7% total brightness. On Bullion, the mean dot product of actual and substituted receiver normals was .171. The sampled first contribution for those receivers changes from 1.009 to 1.110 when replacing only receivers and 3.728 when also replacing donors. Strata raises normal agreement to .797 and gives 1.020, 1.385 and 1.322 on its covered subset. This intervention changes both coverage and the sampling population. On Android the dense reverse error falls from 162.88% to 29.06%. The new allocation still loses to Fine on the lamp sweep.
- **Held-out checks.** The [folded room](split-held.csv) passed all new modes. The independent [blind scene](split-blind.csv) includes 6,170 triangles in 15 instances, two fluted columns, thin slats and a hidden reflector. A paired black-wall control isolates the [hidden donor](split-hidden.csv), responsible for about 55% of reference indirect luminance. Dense world recovers 99.86% on desktop. Fast mesh fails the new scene. All other new modes pass its settled total gates through reversal and relocation. A separate experimental 384-site world configuration missed a hidden wall point beyond the lookup radius. This was a coverage stress, excluded from timing.
- **Energy and response.** [Audits](split-audit-summary.csv) show no leakage, blackout residue or diffuse bound violations in the five new CPU variants. First-frame wall response and four-frame lag checks passed against their own settled solutions. Absolute convergence fails on Nocturne. On Android the isolated second cavity still reached 108.32% for World and 150.45% for Strata. Those modes fail the integrated energy check despite zero leakage. The initial distribution underrepresents inaccessible surfaces. This prevents a uniform exposure correction from being safe.
- **Order isolation.** [Paired 768-direction substitutions](split-terms.csv) measure first and later terms against independent 2,048-walk estimates. Even Strata's native desktop later brightness spans 86.32–107.25%. Replacing visible first-hit lighting and querying the remaining four terms at each sampled donor gives 7.63–15.27% total spatial error. No CPU candidate passes the per-order brightness requirement.

### High-sample sensitivity check

The [second stream](split-deep.csv) uses 8,192 independent walks on desktop. Hold view and actual receiver fixed. At each cosine hit evaluate direct illumination there, or substitute its stored direct donor. In both cases add the same four remaining indirect terms queried at the hit. Column entries are total spatial errors in percent. Final column is recovered brightness of the later terms alone.

| View | 128 actual | 768 actual | 4,096 actual | 4,096 substituted | Later brightness |
|---|---:|---:|---:|---:|---:|
| Primary | 12.86 | 7.11 | 5.84 | 9.03 | 82.18 |
| Side | 21.71 | 11.79 | 7.93 | 11.75 | 91.12 |
| High | 17.85 | 7.61 | 4.66 | 5.83 | 96.52 |
| Oblique | 16.31 | 7.58 | 4.84 | 6.80 | 99.28 |
| Reverse | 10.66 | 6.43 | 5.60 | 7.77 | 106.91 |

The side result at 768 is sensitive to sampling. Its reference half-difference is 4.11%. The 4,096 trial passes total error and brightness on this stream but still misses the later brightness guard. It would require 3.77 billion directions per 720p frame without reuse. Even a 16-pixel grid with 4,096 16-bit IDs per tile costs 29.49 MB in visible indices alone. This directly rules out scaling up this representation under the retained limit.

## Offscreen Vulkan

[Shader](../../../../src/integration_testing/gilab/meshgi/split.comp) · [Driver](../../../../src/integration_testing/gilab/meshgi/split_gpu_test.go) · [Costs](split-vulkan-split.csv) · [Views](split-vulkan-views.csv) · [Quality](split-vulkan-quality.csv) · [Stage controls](split-vulkan-stages.csv)

Actual Vulkan 1.1 compute on RTX 4070 and Adreno, 1280 × 720 indirect RGB. The standalone test traces a true primary G-buffer on CPU once per view. A resident threaded BVH handles direct visibility on GPU, followed by four successive gathers and the final visible gather. The shader recovers RGB at depth, normal, instance and albedo samples. World uses full rows and direct evaluation each frame on GPU, with a two-candidate substitution at construction. CPU world uses shorter later rows, support checks during lookup and optional staggered shadows. These are distinct paths. The 64-lane variant distributes each row over one workgroup with a shared memory reduction. No external renderer or frame interpolation.

**Timing scope.** Each motion trial advances the lamp through the same 120 positions, with 32 warm dispatches then 120 measured dispatches. Three independent replays, synchronized through queue idle. Each includes propagation, visible reconstruction and writing 720p output. One cold setup and readback per replay outside timed frames. Record a synchronized static and displaced frame and a changed-pixel signal across the sweep. The GPU does not consume the CPU lighting answer. Sampling diagnostics read the resulting floating-point values before output conversion. Direct CPU comparison at graph sites checks the shadow implementation. Color-mapped captures are for inspection.

CPU camera setup, CPU staging, graph and BVH builds, rasterization, display, UI and gameplay are outside replay. For example, Strata on Android spends 713 ms on initial primary rays, 332 ms on primary screen links and 18 ms packing. Do not add CPU solver update time to GPU replay as the latter already evaluates lighting. Count both copies for memory while retained. The lighting storage column in the CSV counts the GPU graph, atlas or screen rows, work buffers and probes. The whole buffer also includes 2.46 MB of expanded acceleration data, 11.06 MB of primary data and 7.37 MB of output. Standard Strata consumes 12.33 MB for GPU lighting and 33.22 MB total for the mapped buffer alone. On top of this the benchmark holds CPU structures, staging, references and driver objects. Peak working set is unmeasured.

The phone reported Dozing and powered during a spot check. Thermal service returned status 0 at sampled boundaries. Direct GPU frequency was unavailable. Device clocks, queue scheduling, lack of a foreground swapchain and power policy can all affect replay. No settings changed. Treat these as measurements of this harness. Foreground performance, a sustained thermal trial and a physical 2020 phone are open.

### What worked and what failed

- A 16 × 16 pixel tile grid with 128 sampled links per receiver needs 460,800 fresh paths whenever rebuilt. On the desktop, 512 taps at that pitch reduce primary error from 25.41% to 23.88%. Spending the same index budget on 8-pixel tiles with 128 taps gives 17.29%, but every probe coincides with a tile site. Shifting both tile coordinates two pixels gives 20.53% primary, 31.05% side and 12.83% reverse. Keep the shifted result for decisions.
- A view-independent triangular atlas assigns barycentric coordinates to oriented primitives and interpolates three precompiled lighting addresses. It uses 3,500,048 bytes, takes 91 ms to construct for Strata on Android and needs zero new hemisphere rays on a camera cut. The primary buffer must still be regenerated. Phone Strata primary error increases to 32.07% and reverse error to 27.73%. Compact cuts cost but loses detail. These plots and measured view changes do not establish continuous camera performance.
- Desktop Strata checks show zero illuminated pixels in either dark sealed room with all 921,600 pixels covered and positive on each lit control, both screen and atlas. This isolation result coexists with the CPU integrated-energy failure. The CPU arbitrary-hit, blind-scene and dynamic tests do not automatically certify the GPU outputs.
- Stage lengths 1, 2, 6, 7 and 8 dispatch successively through lamp advance, visibility, four indirect propagation passes, visible gather and reconstruction. Length 0 replays only the resolve against a populated buffer. Each has its own submit and wait. Use cumulative comparisons, never sum these independent experiments. Three alternating trials, 32 warm and 120 measured each. Desktop Strata through visibility takes .150 ms, through propagation 1.539 ms, full 1.553 ms. The small nonmonotonic differences are noise.

### Measured Vulkan cost

Times in ms, measured as above. Error columns show the Android primary, positive lamp extreme and camera reversal as percentages. All modes fail quality. Synchronous offscreen time is a separate workload from the earlier fixed-lamp incremental Vulkan ABBA measurements.

| Graph and reconstruction | Desktop | Android | Android p95 | Primary | Lamp moved | Reverse |
|---|---:|---:|---:|---:|---:|---:|
| Mesh tiles | .376 | 18.581 | 21.814 | 43.76 | 57.86 | 51.76 |
| World tiles | .391 | 19.551 | 21.597 | 40.08 | 43.64 | 44.93 |
| Mesh HQ tiles | 1.539 | 126.555 | 127.782 | 27.98 | 30.84 | 66.92 |
| World HQ tiles | .647 | 48.890 | 50.252 | 26.91 | 30.32 | 27.51 |
| Strata tiles | 1.565 | 79.245 | 80.650 | 25.42 | 28.80 | 17.80 |
| Compact atlas | .411 | 15.173 | 18.735 | 37.81 | 42.05 | 43.58 |
| Strata atlas | 1.927 | 93.376 | 94.510 | 32.07 | 33.38 | 27.73 |
| World HQ atlas | .669 | 55.173 | 56.930 | 46.26 | 46.94 | 47.87 |
| Cooperative Mesh tiles | .235 | 17.616 | 19.742 | 43.76 | 57.86 | 51.76 |
| Cooperative Strata tiles | .956 | 69.548 | 72.433 | 25.42 | 28.80 | 17.80 |

CPU-to-GPU direct RGB mismatch normalized by direct luminance was below 7e−8 at the static sample sites tested. That only verifies shadow evaluation for identical sites. Across six views the cooperative and ordinary results match to 1e−4 in sampled brightness and error on each platform. Strata workgroup sharing saved 39% on desktop and 12% on Android. The fast phone measurements were noisy. Serial Mesh trial means were 18.58, 19.98, 13.18 ms. Cooperative Mesh ranged from 13.04 to 19.69 ms. No reliable small speed ranking follows.

For the fast Android Mesh stage profile, median cumulative times were .201 ms lamp advance, 1.387 ms through visibility, 8.016 ms through propagation, 8.273 ms through visible gather, and 13.049 ms complete. The standalone 720p resolve took 15.057 ms median, ranging from 7.83 to 15.29 ms. That it sometimes exceeds a full submission shows why subtraction is unreliable on this device. Both propagation and display independently need attention. Battery readings across groups were 35.2–38.5 °C.

## Next major decision

**Bounded multi-bounce response with a foreground mobile display budget.** Make this a falsifiable comparison of entire representations before extending to E28. First establish a foreground baseline on the phone with native resolution, depth, frame pacing and a direct-only control. Compare a fused raster lookup with the offscreen storage-buffer resolve. A display path consuming the entire target budget cannot be rescued by a faster transport solver.

Then measure how many coefficients a region needs to predict its response to independent incident light distributions across the full bounce series. Compare local factorizations against the explicit cooperative solver and an alternative that preserves directional visibility. E27 compressed surface charts used a different first-hit model. This time derive and validate the later response separately with high-sample inputs, preserving sharp direct visibility and including disconnected space. Test held-out lights, unseen normals, new geometry and lights entering previously dark regions. Include build, memory and invalidation. If the required representation cannot fit at equal error, end this family of fixed-operator research. Do not add another series of diagnostic solver variants before making the decision.

Regression suites below passed. The current work covers standalone GI research and offscreen Vulkan. It does not change game content. No motion-overlay implementation, sustained production cost, Unity or Unreal comparison or 2020 hardware qualification is claimed. Raw logs, SPIR-V, captured images, analysis scripts and source changes are archived under %TEMP%/kaiju-gi-split/split-transport.zip. The compact tables here survive temporary directory cleanup.

## Reproduce

PowerShell from the repository root, with Go 1.27.5, Python 3.10+, Vulkan SDK glslc, and one authorized ADB device. Use a fresh output path when repeating. Only one timing workload per device. The desktop and phone ran concurrently, with each group started as implementations became available. First five CPU groups on the phone used controls, blind, mesh, world, repeat before strata. Desktop also started with the same controls. Group binaries were built from f9a7faf86 and local changes. The mesh build was factored to share graph construction with strata after the initial runs.

```powershell
$out="$env:TEMP/kaiju-gi-split"
$cpu='./tools/gi-operators.ps1'
$gpu='./tools/gi-split-gpu.ps1'
$src='src/integration_testing/gilab/meshgi'
foreach($device in 'desktop','android') {
    $opts=@{Output=$out}
    if($device -eq 'android'){
        $opts.Phone=$true
        $opts.Adb="$env:LOCALAPPDATA/Android/Sdk/platform-tools/adb.exe"
    }
    & $cpu @opts -Name controls -Modes 'indexed,fine,surface' -Suite fixed
    & $cpu @opts -Name blind -Modes 'indexed,fine,surface' -Suite blind
    & $cpu @opts -Name mesh -Modes 'mesh,meshhq' -Suite split
    & $cpu @opts -Name world -Modes 'world,worldhq' -Suite split
    & $cpu @opts -Name repeat -Modes 'world,mesh,indexed' -Suite speed
    & $cpu @opts -Name strata -Modes strata -Suite split
    python -B "$src/compare_split.py" "$out/$device"
    $id=if($device -eq 'desktop'){'standard2'}else{'standard'}
    & $gpu @opts -Name $id -Modes 'mesh,world,meshhq,worldhq,strata'
    & $gpu @opts -Name atlas -Detail atlas -Modes 'compact,strata,worldhq'
    if($device -eq 'desktop'){
        & $cpu @opts -Name deep -Modes strata -Suite deep
        foreach($preset in 'dense','fine','stagger'){
            & $gpu @opts -Name $preset -Detail $preset -Modes strata
        }
    }
    $profile=if($device -eq 'desktop'){'mesh,strata'}else{'mesh'}
    & $gpu @opts -Name stages -Detail stages -Modes $profile
    & $gpu @opts -Name team -Detail team -Modes 'mesh,strata'
    python -B "$src/compare_split_gpu.py" "$out/$device"
}
```

The analyzers require complete trials. A passing Go test reports successful data collection. Inspect failed_checks in split.csv, then inspect the individual Vulkan views and per-order estimates. The two devices need separate comparisons. Older pilot logs gpu and standard on desktop predate the high resolution timer or atlas branch. Only standard2 is used for final desktop timings.

### Regression and diagnostic commands

From src/integration_testing/gilab with the same output variable, after shader compilation.

```powershell
$env:KAIJU_GI_GPU="$out/desktop/standard2"
go test -tags gisplit -count=1 -cpu=4 -run '^TestSplitGPUIsolation$' -v ./meshgi
$env:KAIJU_GI_GPU=''
go test -count=1 ./... ../../tinybvh/... ../../rendering/offscreen
go vet ./... ../../tinybvh/...
go vet -tags gisplit ./meshgi/...
go test -count=1 -tags debug,editor,filedrop,rawsrc -run '^TestGITexture' ..
go test -count=1 -tags purego ./meshgi/... ../../tinybvh/...
go test -count=1 -tags F64 ./meshgi/...
go test -count=1 -race -cpu=4 ./meshgi/... ../../tinybvh/...
$env:KAIJU_GI_27='1'
foreach($flag in '0','1'){
    $env:KAIJU_GI_STRATA=$flag
    go test -count=1 -v -cpu=4 -run '^TestConnectedSubstitution$' ./meshgi
}
```
