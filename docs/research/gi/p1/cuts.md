# Footprint cuts in rectangular charts

**Reject before lighting.** The sealed state alone requires at least 318 new sites on exact authored boxes or 336 on the rebased SDK geometry. Both exceed the 256-site limit. This bound applies to cuts preserving the existing grid lines and assigning unique values to exposed corners. A different spatial layout could move or merge existing samples.

## CPU screen declared before counting

The [same-site experiment](borrow.md) ruled out a single replacement for receivers on opposite sides of Control. Follow [CURRENT](../CURRENT.md) with the existing Gallery, both geometric states and unchanged adaptive levels. Preserve uncut chart resolution and existing samples. Intersect each foreign closed box reaching the outward receiver plane with its quad. Split on the exact footprint coordinates and existing grid lines. Skip covered rectangles. Share a corner between neighboring exposed rectangles and separate disconnected corners, even if their coordinates coincide. This keeps both sides of a thin wall distinct.

* Start with the conforming rectangular grid, preserving the uncut regions' original spacing. Count screen-independent charts regardless of viewing direction. Report the counts for all faces and with a favorable exclusion of fully metallic receivers. Evaluate exact authored geometry and the rebased FP32 field with its normal lift. Do not merge distinct edges by rounding or remove a thin blocker. Count each new exposed corner once, with zero additional cost for existing exposed grid sites in the optimistic bound.
* If the grid exceeds the cap, test a lower bound from the actual footprint boundary. Omit every optional cut extension and charge only exposed footprint corners and intersections with preserved grid lines, allowing free interior transitions. Distinguish this bound from alternate meshes or lower resolution. Check the 256 additional site and 64 KiB additional index limits **before** any source search or new ray budget. Quote counts per state and report the effect of both retained states.
* If admissible, require shared, visible one-sided incident estimates using the same paired origins, preserved dark controls, zero blocked contributions, no cracks or new wedges, ≤15% normalized absolute luminance error and 95–105% brightness at both independent contact groups, and better aggregate error on the [frozen U5 samples](unity-walks.md). Keep uncut output as control. No new renderer or expensive reference run. One screen and a correctness correction only.

## Count

Each row tests 138 oriented quads against the other 22 boxes. Clip the outward intersections to the chart and keep only positive areas. A full ordered grid extends each coordinate through the chart. The optimistic lower bound charges only where the exposed footprint turns a corner or crosses an existing grid line. It drops every optional subdivision outside the contact and charges zero for every old grid vertex, including any now-buried sample.

| Input | Cut charts | Footprints | Added lines | Exposed rectangles | Full added sites | Corners + grid intersections | Index bytes |
|---|---:|---:|---:|---:|---:|---:|---:|
| Authored sealed | 13 | 25 | 54 | 1,478 | 633 | 40 + 278 = 318 | 15,820 |
| Authored open | 11 | 22 | 48 | 1,101 | 549 | 40 + 194 = 234 | 12,236 |
| SDK sealed | 17 | 29 | 66 | 1,688 | 740 | 44 + 292 = 336 | 17,892 |
| SDK open | 15 | 26 | 60 | 1,311 | 656 | 44 + 208 = 252 | 14,308 |

The index estimate uses one 32-bit directory entry per quad. Each cut chart adds two 16-bit dimensions, 32-bit coordinates and four 16-bit source indices per dense rectangle, including a sentinel for covered rectangles. Both states together take 28,056 bytes authored or 32,200 SDK. Neither figure includes new lighting data. Even giving back **all** old stored slots on the affected quads including their diagonal duplicates, the full layout would still add 399/343 authored or 472/416 SDK sites. Excluding metallic receivers did not reduce the exposed cut counts.

The largest authored boundary costs were 84 on the sealed Partition's two sides, 66 on West, 58 on Atrium and 28 on Soffit. Opening the door removes those 84. The floor alone adds six boundary positions at exactly authored coordinates. SDK rounding brings it to eight. Two VaultFloor coordinates are less than 0.08 µm from old grid lines and quantize to the same FP32 values at the rebased origin. The exact authored count, where the edges already coincide, still rejects. Neither counting scheme justifies merging thin geometry silently.

I verified the lower bound twice. The first pass checks the four adjacent quadrants at each grid point. The second sweeps the original box edges and merges collinear stretches of the exposed perimeter before enumerating intersections. They agreed on every chart in both poses and both coordinate systems. Aligned and unaligned 1 mm dividers, duplicate footprints and disconnected quadrants also passed. Each state used 3,036 rectangle and plane pair checks. There were zero donor segment queries and zero new lighting rays. The capacity check stopped work before any interpolation, visibility or visual claim.

At 168 directions, 6,228 existing sites use 1,046,304 of 1,048,576 visibility rays. Even 14 new full sites exceed that transport limit. The optimistic SDK sealed count alone would require 56,448 extra directions at the same per-site budget. This rules out adding full sites at the stated density before considering storage or acceleration.

Run the [CPU census](../../../../tools/gi-production/verify/comparison/unity/cuts.py) from the repository root with the U5 dependencies.

```powershell
python -B tools/gi-production/verify/comparison/unity/cuts.py
```
