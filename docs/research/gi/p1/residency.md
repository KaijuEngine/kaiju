# P4 control for isolated opaque regions

## Connected pair control at dd381ee5d

The [new regression](../../../../src/rendering/gi/incident/regions_connected_test.go) treats two completely loaded neighbors with closed exterior walls as one transport domain. It uses caller-supplied membership and exterior closure. The fixture assembles both halves at the same generation. The production cache still rejects a nonisolated region. One missing or stale member blocks a new publication. This cannot prove the closure of imported content.

From src run `go test -count=1 -v -run '^TestRegions' ./rendering/gi/incident` and repeat with `-race`. Both passed on Windows. Every site matched a separate fresh solve on the whole room. A black receiver floor had incident RGB (0.114548, 0.076365, 0.038182) from the opposite side. Closing the divider gave zero. Reopening at half power gave (0.057274, 0.038182, 0.019091). Removal gave zero. Full power and eviction followed by reload both recovered the original value. There were 200 sites open and 220 sealed. Retained bytes peaked at the 5,448-byte test cap with two evictions, nine misses and zero final pins. This excludes construction scratch. Solving the complete connected group cannot establish scalable district residency.

## Earlier isolated-region test

The [CPU cache](../../../../src/rendering/gi/incident/regions.go) checks whether a pending frame can retain its exact chart through a region replacement or eviction. This is a host control within the [streaming milestone](../ROADMAP.md). The production game has no dependency on this cache.

[Dynamic](../../../../src/rendering/gi/incident/dynamic.go) retains two whole-scene solutions with mutable light updates. Regions keeps only the immutable output charts of independent [guided solves](../../../../src/rendering/gi/incident/propagation.go). It drops the temporary geometry, hierarchy and transport links after solving. A source, material, geometry or level change requires a new generation and a fresh solve.

## Caller contract

1. Use one cache per world. Allocate dense IDs from 1 through MaxRegions. Keep a monotonically increasing, nonzero publication generation per ID. Advance it even on refill of identical content. The fixed directory remembers the highest accepted generation after eviction or retirement.
2. Set Isolated only when the submitted opaque geometry and point lights contain all transport and visibility dependencies. The caller must prove isolation. Unknown or connected regions return ErrRegionTransport when left unasserted. No geometric boundary check can establish isolation here.
3. Call Publish with immutable inputs until it returns. Builds are serialized. Readers can finish while a new solve runs. A failed publication leaves the prior chart under its original key. A frame must request its exact generation, even on failure.
4. Pin each pending frame's key. Call CopyTo with nil for the site count, then pass a destination of that length. Apply the receiver response once in material shading. After completion or cancellation call Release once. Copies share the same ticket. Retire removes an exact generation from lookup immediately. Its storage survives until every existing pin has been released.
5. Count a missing result as unknown visibility with no coarse fallback. Record the unsupported coverage and disable the affected contribution. Never substitute an earlier chart, an open boundary or an unoccluded sky. Handle pressure by releasing completed work or reducing demand. The cache never forces release of pending work.

## Reproduce

Run the [host tests](../../../../src/rendering/gi/incident/regions_test.go) from the repository's src directory with Go 1.27. The race check needs a supported race toolchain.

```powershell
go test -count=1 -v -run '^TestRegions' ./rendering/gi/incident
go test -race -count=1 -run '^TestRegions' ./rendering/gi/incident
go test -count=1 -run '^Test(Regions|Dynamic|Propagation)' ./rendering/gi/incident
```

All three commands passed on the Windows development host. The five region tests include a 24-room walk, a jump to ID 128 and revisits. The closed rooms vary wall reflectance and point intensity. Each has twelve faces, 72 sites, 32 directions, cell width 0.2 and three diffuse orders. All 33 publications agreed site for site with fresh guided solves, including completion of frames after subsequent publications. This checks identity and lifetime. A shared solver cannot independently establish transport accuracy.

| Traversal observation | Result |
|---|---:|
| Configured IDs / simultaneous generations / pins | 128 / 4 / 3 |
| Evictions of unpinned least recently used charts | 29 |
| Deliberate misses before loading and after eviction | 39 |
| Retained peak on this host | 4,992 bytes |
| Active / retired / pending at finish | 4 / 0 / 0 |

Other tests fill all pin and generation slots, retire a lit and a black chart together, reject release after slot reuse, read concurrently with replacement, and verify all chart storage returns after final release. A separate byte limit admits exactly two small charts. A larger replacement fails atomically while the prior version is pinned and succeeds after release. One byte below a single chart's requirement fails. Invalid identity, old or duplicated publication, malformed lighting, missing isolation and short output buffers are exercised.

## Limits

MaxBytes charges the cache structure, fixed directory, generation and reader records and chart capacities. MaxGenerations includes retired pinned charts. The logical retained peak excludes the candidate being built, input and destination copies, transient solver memory, allocator and garbage collector overhead, driver and graphics resources. Measure the full simultaneous peak before quoting production residency. Linear slot scans and repeated oldest selection can become expensive under large eviction bursts. This fixture measures no refill or rendering costs.

The [architecture](../ARCHITECTURE.md) also requires cross-region light, coarse boundaries, influence-aware prioritization and hidden coverage. Real streaming IO, cancellation of builds in progress, GPU publication fences, visible transitions, hardware tiers and sustained desktop and Surface Duo 2 qualification remain unverified. P4 remains open.

## Independent 256-room pressure replay

The [streaming verifier](../../../../tools/gi-production/verify/streaming/main.go) matched **115,884 RGB sites per replay** through 282 evictions and 32 reloads. Both replays drained the cache to its original metadata size. A synchronous refill alone took **10.975 ms at P95** on the host. That exceeds the 1.5 ms desktop incremental GI allowance if the frame has to wait for it. A small retained chart does little to reduce the time or temporary storage required to build it.

Run from `src` in a fresh PowerShell session. The measurement used Windows amd64, Ryzen 9 5950X, Go 1.27.5 and `853204c7b` with the local Regions and parallel construction changes.

```powershell
$env:GOMAXPROCS = "4"
go vet ../tools/gi-production/verify/streaming/main.go
go run ../tools/gi-production/verify/streaming/main.go
```

The 16 × 16 grid spaces rooms 128 world units apart. Each closed room has 12 inward-facing triangles. Dimensions, reflectance, one to three point lights and level 3–5 charts vary by room. Chart sizes are 120, 180 or 252 sites with 64 directions per site, cell width 0.15 and eight diffuse orders. The verifier builds a fresh field outside the cache for every original room and edited state. Comparison requires exact equality of finite nonnegative RGB values, including reads after replacement and eviction. This isolates cache behavior using the same transport math on both paths.

Each row starts by moving and recoloring one lamp while a pending frame holds the prior generation. Both pins stay live through the next 15 loads. A third reader checks current and previous charts. The walk then jumps seven rows at a time modulo 16 for two complete cycles. Each return to an evicted room must miss, refuse republishing the old key and produce the edited chart under a new generation. Retired pins must still return their original chart.

| Observed during each replay | Result |
|---|---:|
| New rooms / replacements / reloads | 256 / 16 / 32 |
| Cached return checks / deliberate misses before refill | 288 / 32 |
| Peak active / retired / pinned readers | 7 / 1 / 3 |
| Maximum simultaneous generations / pin limit | 8 / 3 |
| Retained peak / limit | 16,064 / 16,384 bytes |
| End of route active / retired / pinned | 6 / 0 / 0 |
| Independently counted final chart payload / fixed metadata | 13,248 / 2,816 bytes |

One timing replay used Kaiju's high-resolution timer with nearest-rank P95. `Publish` includes the cold solver, current lighting, admission and eviction. Input generation, the fresh controls, checks and final retirement run outside the intervals. The original host clock returned zero for single cached reads and some batches. The timed repeat used QueryPerformanceCounter and batches of 4,096 reads after checking each cached return. Warm read percentiles describe batch averages, with a preallocated destination and no concurrent writer.

| CPU operation | Samples | Mean | P95 | Worst |
|---|---:|---:|---:|---:|
| All publications | 304 | 8.241 ms | 11.577 ms | 13.145 ms |
| Evicted refill subset | 32 | 7.940 ms | 10.975 ms | 12.611 ms |
| Cached Pin, CopyTo and Release per read | 288 batches | 51 ns | 80 ns | 173 ns |
| Gross Go bytes allocated per publication | 304 | 990,365 | 1,493,720 | 1,501,912 |

A separate allocation replay collected garbage before each publication and suppressed automatic collection until the post-call sample. No collection occurred inside a sample. The largest increase in uncollected Go heap was 1,501,912 bytes. The largest post-call heap sample was 2,684,840 bytes including inputs, reference charts and unreachable scratch. These values include allocation overhead visible to Go and exclude process memory outside the Go heap. They cannot establish peak live working memory on a target device.

This workload exercises isolated room identity, invalidation and pressure. It lacks connected district geometry, streamed asset IO, continuously moving sources, asynchronous cancellation, graphics fences, shader sampling, frame pacing and visual transition checks. These timings cannot establish a production game delta or a phone tier.
