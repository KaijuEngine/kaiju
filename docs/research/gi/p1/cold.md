# First build after a partition change

**The first build is still a visible stall.** The Gallery CPU constructor fell from 497 to 152 ms sealed and from 526 to 166 ms open on this desktop. The new path preserves the serial donor choices and light values. It only helps when a snapshot is missing. Returning to a resident snapshot and updating an existing field are separate measurements.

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
