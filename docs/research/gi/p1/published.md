# Original triangles with live publication

The [padded replay](published-padded.mp4) shows GI off on the left and updating GI on the right at 1280 × 720 per arm. The Windows package in `.cache/Afterlight-Published-Windows.zip` contains the executable, matching archive and three launchers. Use `shared.cmd` for the live tour. The [compact instructions](compact.md#reproduction) and [Android runner](../../../../tools/gi-production/android/README.md#published-surface-illumination) rebuild the trial. This is a diagnostic SDK, limited to one Gallery view, opaque paired triangles with a common diagonal and the five Studio materials. Keep GI off by default.

## What changed

The [builder](../../../../tools/gi-production/publish.py) replaces a fixed input texture with the live compact field and [adaptive scatter](../../../../tools/gi-production/testdata/published_atlas.go.txt). The image starts at zero. After frame acquisition and light selection the game solves, packs RGB linearly into RGBA8 and queues the change before the transfer recorder runs. The first attempt froze the lookup before the lamp existed. The corrected frozen control waits for a real light before locking the revision. Both active arms use the same texture binding, mesh, sampling pattern and material response. The disabled arm selects ordinary shaders. The comparison excludes synchronous image capture.

The [original](padded-compact.txt) and [additional](padded-holdout.txt) point sets use [guarded padding](compact-recovery.md) at buried sites. The [independent replay](padded-verification.md) confirms all 363 off frames match the older control. Every blackout frame matches off exactly. Quantized bilinear interpolation passes 17 lit probes, though a small change at Pier-inner disappears. The earlier [unpadded verification](published-verification.md) and its footage remain separate. These are point and coverage checks. Whole-view indirect error, off-screen supply under changing light selection and arbitrary material behavior remain unverified. [Duo 2 pixel replay](published-pixels.json) failed repeatability with the feature off. The [barrier test](parity.md) and [follow-up shader trial](late.md) address different parts of the problem.

## Matched cost

Each route has three mirrored trials of 120 timed submissions per block, 720 per arm. All values are milliseconds. The P95 is from paired differences at matching ticks. Host intervals include overlapping work. GPU pass values cannot be added to them.

| Device and route | Off mean | Frozen Δ | Live Δ | Live Δ P95 | Live opaque GPU Δ |
|---|---:|---:|---:|---:|---:|
| Duo 2 tour | 26.451 | 4.057 | 4.070 | 4.889 | 4.109 |
| Duo 2 idle | 25.216 | 3.849 | 3.828 | 4.544 | 3.915 |

The RTX 4070 measured +0.927 mean and +1.912 P95 in motion, +0.039 idle mean. Moving means were +1.298, +0.723 and +0.758. The P95 misses by 0.412. Field updates run before the command recording interval. Use the full submission interval for judging cost.

[Desktop blocks](published-desktop.zip) and [summary](published-desktop.json). [Duo 2 blocks](published-duo.zip), [summary](published-duo.json) and [GPU passes](published-passes.json). Mobile idle exceeds the allowance by 3.528 ms and moving mean by 1.070 ms. Nearly the entire penalty is present even with frozen updates. Retire this shader order for further transport work. The matched timing alone cannot isolate sampler latency from shader register pressure or changes to the pipeline. Test a later environment evaluation with identical off shaders.

## Memory and limits

The field retains 7,961,772 bytes. The displayed CPU total is 8,160,520 bytes including the field. Desktop GPU accounting is 384,736 bytes and Duo 2 reports 404,640 bytes. Add 4 MiB per active staging slot at default capacity, three and five slots respectively if all active slots allocate for this update. A conservative charge of all those rings takes the two totals to 21,128,168 and 29,536,680 bytes. Each changed frame also queues a 147,456-byte slab before staging. The reported upload includes that image and 9,936 bytes of redundant static coordinates after warmup. Transient builder memory, retained queue capacity, driver rounding and allocation lifetimes need peak measurement. No 32 MB pass follows.

The shader permutation has no general fallback for missing descriptors. The scout cook is unsuitable for deployment. No sustained or target-device qualification follows from these blocks. The [authoring checks](dedicated-authoring.json) cover the source project. A full artist inspector review is outstanding.

| Artifact | SHA-256 |
|---|---|
| game.exe | `1d9c07464110f91f9566e3b0c328da220bdbc22f2851dcaaf2beef51102dd090` |
| game.dat | `4e4bd345f4ef025bc5cb471751d82423bc6a8998311b6977746f41e9553a35aa` |
| APK | `344333bfee330ae592f2823c83a889bc9ddd0c28a85f596ebc3a02a254daa212` |
