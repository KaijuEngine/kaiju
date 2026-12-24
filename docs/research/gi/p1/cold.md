# First build after a partition change

**The first build is still a visible stall.** The Gallery CPU constructor fell from 497 to 152 ms sealed and from 526 to 166 ms open on this desktop. The new path preserves the serial donor choices and light values. It only helps when a snapshot is missing. Returning to a resident snapshot and updating an existing field are separate measurements.

## Measured first opening on Windows

The R8 Gallery with [guarded stored output](stored.md#independent-blit-destinations) fails the first-opening budget. Two alternatives reduced the observed host stall, but even the fastest opening took 92.94 ms. Keep both schedules private. The test used Windows Vulkan, RTX 4080 SUPER, Ryzen 9 7900X with 24 logical processors, 1280 × 720, orders16 and 168 directions. Each player ran fresh off/shared, shared/off and off/shared pairs. Each process contributed all 120 intervals beginning at tick 34.

| Private player | First open Δ ms | Record Δ ms | GPU Δ ms | Reseal Δ ms | Return Δ ms |
|---|---:|---:|---:|---:|---:|
| Stored with three tracers | 132.545 | 132.358 | 0.013 | 0.295 | 0.347 |
| Eight tracers | 99.014 | 98.929 | 0.019 | 0.230 | 0.355 |
| Eight plus two visibility workers | 96.481 | 96.298 | 0.007 | 0.442 | 0.279 |

Deltas are paired means against that player's own off mode. The geometry changes at sequence 41. Record and GPU samples are in CSV row 42. The long host interval ends at tick 43. The same offsets apply at 81 and 121. No launch reused a stored frame on the changed sequence or following three sequences. All 18 runs resumed reuse at 45, 85 and 125. All 453 PNGs per variant matched the stored player exactly. This does not test sustained motion or any mobile worker policy.

The [overlay generator](../../../../tools/gi-production/cold_schedule.py) allows at most eight trace workers, with the same total of up to 8,192 rays across 16 slots. On Gallery, five additional 276-element proposal arrays cost 110,400 bytes at 80 bytes per element plus worker and channel overhead. The open CPU benchmark on six iterations averaged 87.475 ms, 10,727,982 allocated bytes and 8,269,060 retained. Of 2.33 CPU-seconds sampled, 1.68 went to tracing and 0.37 to serial representative selection. These overlapping CPU costs do not sum to elapsed time.

The second schedule assigns first keys in trace order, uses [separate visibility workers](../../../../tools/gi-production/testdata/cold_keys.go.txt) for the unchanged short segments and commits donor IDs in order. Extra payload is bounded by 8,192 × 16 bytes of pending candidates plus 65,536 × 14 bytes of first positions and IDs, excluding allocator rounding, stacks, page pointers and channels. Cold equality tests with one versus nine or eleven available processors matched the sealed and open caches and 199,296 vectors. The incident tests passed, including cancellation. The split cold tests also passed under the race detector. Neither approach makes an exhaustive rebuild cheap enough.

Extract [the evidence](resume-cold.zip) and pass its disjoint, lanes and keys subdirectories in sequence to `python -B tools/gi-production/retention_door.py`. The archive includes timing records, generated Go sources, identities, tests, profiling text and image summaries. Its SHA-256 is `3e828785c675a6e0b18c18fdf2490ee3980be6f4c7b44247e6c62a1f4fb0d774`. For a fresh trial, use `python -B tools/gi-production/cold_schedule.py .cache/gi-disjoint/gallery OUT` with a fresh absolute directory and add `--split` for the second schedule. From the disjoint project src directory run `go build -overlay OUT/over.json -tags=surfacegi,uniformmaps -o OUT/gallery/build/game.exe ./` substituting that absolute path. Keep the same game.dat and the [door settings](door-verification.md).

## Scope and control

The control is the serial compact constructor from the working tree based on `853204c7b`, before this optimization. Its `field.go` and `donor.go` SHA-256 prefixes were `dd8bb3bf083a` and `63deef786f1e`. Label mobile runs built with that SDK **previous serial construction**. No phone, GPU, frame or sustained measurements were made here.

The [Gallery test](../../../../tools/gi-production/verify/truth/cold_test.go) rebuilds each pose with 276 faces, 6,228 sites, 168 directions, 35 cm donor cells and 16 orders. It uses the authored stone texture and the [door control](../../../../tools/gi-production/PLAY.md#optional-moving-partition) at Y = 2 m or 12 m. Each iteration creates a fresh field. Input reconstruction, level selection, light evaluation, rendering, upload, scene cache hits and display costs are outside the timer.

On Windows amd64 with Go 1.27.5, a Ryzen 9 5950X and GOMAXPROCS=4, Go's sampling profiler faulted inside `runtime.sigprof`. That run was discarded. Temporary elapsed-time probes in the serial constructor measured 448–482 ms for tracing and compression, including 87–119 ms for proposal allocation and 96–116 ms for assigning representatives. The comparison below used uninstrumented constructors.

## Construction

The [worker pipeline](../../../../src/rendering/gi/incident/cold.go) traces independent windows of consecutive sites. Splitting a triangle across windows keeps its original face number and sample seeds. At most three workers each own two slots. The calling goroutine consumes completed blocks in ascending site order while workers trace ahead. Only this goroutine changes the donor table. It still tests visibility to the first representative, including cases where the representative is blocked. Invalid material samples and capacity failures cancel and join all workers before returning.

The serial path remains for one logical processor, fewer than 512 sites, more than 512 directions, more than 512 faces and unguided builds. All worker windows together hold at most 64 rows and 8,192 rays. With float32 and 64-bit indices, hit and material arrays occupy at most 229,376 bytes and the three proposal arrays at most 122,880 bytes. These are temporary array bounds. Go stacks, channels, allocator rounding and pre-existing build storage are additional. The retained field has no extra tracing buffers.

## Results

Each block measured four constructor calls per pose. The order was serial, pipeline, pipeline, serial. The table shows block means. Allocation columns report mean cumulative Go bytes allocated per call, which cannot establish peak residency.

| Pose | Constructor | First block ms | Second block ms | Mean ms | Allocated B | Retained B |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Sealed | Serial | 507.759 | 486.829 | 497.294 | 11,434,893 | 8,461,860 |
| Sealed | Pipeline | 148.366 | 155.741 | 152.054 | 11,674,289 | 8,461,860 |
| Open | Serial | 509.861 | 541.451 | 525.656 | 11,944,416 | 8,960,548 |
| Open | Pipeline | 166.842 | 164.541 | 165.691 | 12,219,692 | 8,960,548 |

The first alternative waited for each batch to finish before selecting representatives. It averaged 257.9 ms sealed and 269.8 ms open in three preliminary calls per pose. Overlapping those operations reduced wall time further. No sample budget, proposal, visibility test, stored link or propagation arithmetic changed. The timed pipeline snapshot had `cold.go` prefix `a603612e6398` and included the directional and spot light extensions with no extra light types active. A later optional emission hook added 32 bytes to both current field headers. Rechecking serial and pipeline with that hook produced matching retained sizes of 8,461,892 and 8,960,580 bytes for the two poses.

## Verification

A separate scratch test compared the frozen before and after binaries. The same implementer ran both checks. Independent reviewer sign-off remains separate. Digests of ordered donor data, all weighted links and propagation metadata matched. Raw float32 output bytes also matched across 15 lamp positions and a blackout. The digest prefixes below identify that run.

| Pose | Donors | Links | Stored data SHA-256 prefix | Output SHA-256 prefix |
| --- | ---: | ---: | --- | --- |
| Sealed | 10,048 | 465,521 | `17ed46dd6a9c2cc4` | `5198f342e2029f20` |
| Open | 10,616 | 495,292 | `47220e69f50f3194` | `3e9ff0eca0781665` |

The checked-in test independently compares the current one-processor and four-processor constructors. Comparing the entire Go object initially flagged the BVH's configured worker count. The test now compares exact numerical data in the cache, including donor IDs, taps and weights, plus surfaces, seams, padding, total storage and every channel of 199,296 lighting vectors. The [package tests](../../../../src/rendering/gi/incident/cold_test.go) also cover worker counts 2, 3, 4 and 8, temporal updates, emission, invalid samples, donor overflow and scratch bounds. The incident suite and focused race checks passed.

Run from the repository root in PowerShell. The benchmark's one-processor case exercises the retained serial fallback. The historical control above used four processors with serial compact tracing. Reproducing that exact scheduling comparison requires the prior source snapshot.

```powershell
$env:KAIJU_GALLERY_INPUT = Join-Path $PWD '.cache/gallery-cold.json'
New-Item -ItemType Directory -Force .cache | Out-Null
python -B -c "import runpy,pathlib,os; scene=runpy.run_path('tools/gi-production/verify/truth/truth.py')['scene']; pathlib.Path(os.environ['KAIJU_GALLERY_INPUT']).write_bytes(scene().encode())"
$files = (Get-ChildItem tools/gi-production/verify/truth/*.go).FullName
Push-Location src
go test -count=1 ./rendering/gi/incident
go test -race -count=1 -run '^TestCold' ./rendering/gi/incident
go test -v -count=1 -run '^TestGalleryColdConstruction$' $files
go test -run '^$' -bench '^BenchmarkGalleryColdConstruction$' -benchtime 4x -benchmem -cpu '1,4' $files
Pop-Location
```

## Optimistic selective repair

The [row test](../../../../tools/gi-production/verify/truth/repair_test.go) independently rebuilds each layout. It ignores donor ID renumbering, then compares ordered face IDs, exact RGB weights and FP32 donor positions transformed back to world space. Even equal rows can have changed visibility, seam or propagation dependencies. Empty rows carry no useful links. Reproduce with the environment and truth file list above and `go test -v -count=1 -run '^TestGalleryRepairCeiling$' $files` from src.

The Y origin changes from 1.99999988 to 6.90000010 m. Of 4,756 nonempty open rows, 967 had the same length as their sealed row, 709 also had the same faces, 142 also had the same weights and 99 also had the same positions. Only **9,784 of 495,292 open links (1.975%)** survived unchanged in those rows. Another 1,439 rows were empty in both states. Even length alone admits only 97,200 links.

For diagnosis, a Go overlay replaced the successful return of sceneCenter with the sealed center `matrix.Vec3{1.6000001430511475,1.9999998807907104,0}`. Of 4,756 nonempty rows, 1,041, 897, 875 and 570 respectively met the four cumulative checks. The total changed to 494,951 links and only 51,345 (10.374%) met the final test. This changed the construction, so it cannot stand in for R8. Neither comparison approaches the 66% working screen. Reject whole-row reuse as the sole remedy. Smaller dependencies would have to account for new sample directions, previously missed paths and the first donor in each cell.
