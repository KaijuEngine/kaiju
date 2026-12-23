# Independent CPU checks for changing geometry

**Repeated door states are cheap when both fit. Continuous edits exceed the desktop budget even for five triangles.** This is a correctness control for snapshot replacement. It exercises the CPU [dynamic field](../../../../src/rendering/gi/incident/dynamic.go) outside the game. The desktop target is 1 ms mean and 1.5 ms P95 for the complete diffuse increment. Geometry changes alone consumed more than both in these tests.

## Correctness

All six [tests](../../../../src/rendering/gi/incident/dynamic_test.go) passed. Every accepted edit and its unchanged repeat were compared at all sites, bit for bit, against a freshly constructed guided field. The tests also check finite nonnegative values and retained storage.

- A sliding black door crosses only the reflector-to-receiver segment. The test covers open, half-open, closed, deformed, closed again, reopened and removed. A second screen crosses only the lamp-to-reflector segment. The center site must match an [independent projected-area integral](../../../../src/rendering/gi/incident/independent_test.go) within 8% per channel on each positive control. All receiver sites must be exactly black when sealed.
- Receiver translation, a single-vertex bend, blue and black reflector edits, a change in receiver reflectance, subdivision changes, face reordering and removal and reinsertion of donors and lamps all responded on the first call. The API accepts point lights and per-face albedo. Emission, transparency and textured deformation remain untested.
- The same warm pair occupied 50,112 bytes before and after 96 edits. Rejecting a replacement one byte over budget preserved the active field. Invalid lights, geometry, connectivity, material and configuration limits were rejected. The minimum budget check includes the empty owner object.
- With 287,296 bytes the alternating doorway took two builds and eight returns. At 177,376 bytes it took ten builds and zero returns. Neither case reused stale lamp values. An invalid lamp on a return left the active geometry and revision counters intact.

The [subsequent temporal correction](temporal-verification.md#moving-screen-regression) added first-order and subdivision storage. All six dynamic tests passed again. Retained bytes for the 96-edit warm pair increased to 50,944. The two and one snapshot limits increased to 288,368 and 178,032 bytes, respectively. Build and return counts were unchanged. The measurements below cover the initial implementation.

## Update costs

The [raw results](dynamic-verification.txt) use an AMD Ryzen 9 5950X on Windows amd64, Go 1.27.5 and two Go threads available for Go execution. Each trial warmed up for 32 updates and measured 120 more, repeated three times. Values are unpaced wall time around `Dynamic.Update` using the Go benchmark clock, which accesses QueryPerformanceCounter on Windows. A preliminary `time.Now` probe rounded short calls to zero and was discarded. The corrected timer still has 100 ns granularity. Interpret the fastest two cases as below 1 μs. P95 is nearest rank within each trial.

| Update | Mean ms, 0.001 m cell | Mean ms, 0.35 m cell | Trial P95 range ms, 0.35 m | Mean allocated bytes/update, 0.35 m |
|---|---:|---:|---:|---:|
| Unchanged | <0.001 | <0.001 | <0.001 | 0 |
| Lamp motion | 0.126 | 0.082 | 0.102–0.108 | 1,024 |
| Alternating door, both cached | <0.001 | <0.001 | <0.001 | 0 |
| Same door, previous state evicted | 3.051 | 2.394 | 3.041–3.238 | 122,146 |
| Door moving through 13 positions | 3.788 | 2.793 | 3.022–3.370 | 150,679 |
| Receiver bending through 13 poses | 2.284 | 2.059 | 2.256–2.570 | 111,798 |

The receiver and reflector occupy three triangles with 30 sites. Inserting a door adds two triangles and 20 sites. Both runs use 168 directions per site and four orders. The alternating pair uses identical inputs with two budgets. Each cached update returns a previous solution with unchanged lights. Each evicted, sliding or bending update rebuilds. The benchmark excludes generating inputs, frame publication, GPU work and any driver costs. Allocated bytes measure Go allocation traffic. Retained bytes exclude construction scratch and allocator overhead. These measurements cannot qualify mobile performance or interactive rendering.

The solver must handle new poses without rebuilding every visibility relationship. The fresh comparison remains a check for invalid incremental repair, especially for changes to proposal density or lamp visibility away from receiver rays.

## Replay

Run from `src` outside hardware timings.

```powershell
$env:GOMAXPROCS = '2'
go test -count=1 -run '^TestDynamic' -v ./rendering/gi/incident
go test -count=3 -cpu=2 -run '^$' -bench '^BenchmarkDynamic' -benchtime=120x -benchmem ./rendering/gi/incident
```
