# Local triangles at solid contacts

The [axis grid](knots.md) needed more subdivisions than the bench allowed.
Constraining just the exposed perimeter and triangulating the space around it
fits both archived door states. This is a CPU geometry screen on Gallery's
axis-aligned boxes. The controls remain unchanged. Lighting, propagation,
motion, live memory and device cost require separate measurements.

## Replay

Use the [U5](unity-walks.md) Python environment from the repository root.
These checks verify the [archived fields](resume-contacts.zip) and Gallery
inputs. They require no triangulation library or game build.

```powershell
python -B tools/gi-production/verify/comparison/unity/localmesh.py
python -B tools/gi-production/verify/comparison/unity/localmesh.py --medial
python -B tools/gi-production/verify/comparison/unity/localmesh_origins.py
```

[localmesh.py](../../../../tools/gi-production/verify/comparison/unity/localmesh.py)
uses level pairs from fields 1010 and 1041. Authored coordinates keep decimal
box contacts for the independent reference. SDK coordinates use FP32 vertices,
placement, rebasing and an outward plane lift as in
[cuts.py](../../../../tools/gi-production/verify/comparison/unity/cuts.py).
The SDK has four additional partial charts from rounding. Keep both sets of
results. A completely covered or unaffected pair keeps all its original slots
in this budget.

## Construction and correction

Each affected pair retains every exposed regular position, including perimeter
positions. It gains the visible turns of the footprint union. A constraint
longer than two regular cell diagonals gets the minimum number of equal pieces
to meet that bound. Disconnected wedges at a point receive separate vertex
IDs. Shortest visible noncrossing chords complete the triangulation, with ties
broken by lexicographic vertex order. The builder sorts all pairs within one
chart and tests against earlier edges. This is an offline construction cost.

The first SDK trial formed exact regular positions before FP32 storage. At
VaultFloor two positions near Control collapsed onto a straight boundary when
packed. That left two degenerate triangles out of 2,472 sealed and 1,778 open.
Round the SDK positions **before** constructing the graph, then use integer
orientation and area checks. The corrected output has 2,470 and 1,776 triangles.
No sliver tolerance or blocker shrink is applied.

The original two level-`n` triangles use `(n+1)(n+2)` slots. Merging the
coincident diagonal frees `n+1`. A covered unique point frees one more.
Keep the first old ID for each remaining point. Allocate new points from
unused IDs in increasing order on the same chart, then from other affected
charts in that state. The allocator checks uniqueness. Reusing an ID requires
rewriting its transport and invalidating its old association. It cannot imply
reuse of the old light. In particular, old SDK origins 4457 and 4495 are
buried despite exposed nominal positions. The maximum difference between the
regular coordinates and the archived SDK reconstruction is 0.954 micrometres.

| Coordinates and state | Pairs | Original slots | Diagonal freed | Covered freed | Added sites | Borrowed across pairs | New active on pairs | Active scene | Rays at 168 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| SDK sealed | 17 | 1,694 | 147 | 121 | 136 | 5 | 1,562 | 6,096 | 1,024,128 |
| SDK open | 15 | 1,274 | 119 | 121 | 112 | 3 | 1,146 | 6,100 | 1,024,800 |
| Authored sealed | 13 | 1,496 | 121 | 113 | 124 | 5 | 1,386 | 6,118 | 1,027,824 |
| Authored open | 11 | 1,076 | 93 | 113 | 100 | 3 | 970 | 6,122 | 1,028,496 |

Added counts include 40 and 28 extra boundary positions for spacing in
sealed and open states respectively. Active ray counts assume dormant rows
are skipped. A full allocation of 6,228 rows still costs 1,046,304 rays
against 1,048,576 available, enough for at most 6,241 full rows.

## Point location and topology

The packed directory has 138 four-byte offsets. Each active pair stores
24 header bytes, 12 bytes per vertex (FP32 coordinates, destination slot and
twin or sentinel), four per triangle, and 16-bit offsets and triangle IDs
for `n*n` bins. Each table rounds up to four bytes. A lookup visits one bin
and tests its candidates in order until the first containing triangle.
Each test reads three vertex positions and evaluates three directed edge
functions. Shared edges use a canonical direction. Normalize the edge
values to obtain three weights. The CPU uses FP64 arithmetic on packed
FP32 coordinates, with a rational mode for exact queries.

| State | Triangles | Candidate chords tried | Edge intersection tests | Bin references | Packed bytes | Queries | Triangle tests | Shared edges |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| SDK sealed | 2,470 | 6,594 | 11,944 | 8,906 | 49,980 | 21,655 | 86,761 | 3,396 |
| SDK open | 1,776 | 4,747 | 9,159 | 6,295 | 36,264 | 15,529 | 63,243 | 2,419 |
| Authored sealed | 2,218 | 6,094 | 11,034 | 8,095 | 44,888 | 19,475 | 90,964 | 3,064 |
| Authored open | 1,524 | 4,247 | 8,264 | 5,465 | 31,132 | 13,349 | 57,827 | 2,087 |

The worst bin contains 19 candidates. The longest edge measures 1.74414
ordinary diagonals rounded up. The checks require exact total exposed area,
positive faces, closed half-edges, zero positive-area footprint intersections
and complete perimeter recovery. The reader recovers every centroid, vertex
position and edge midpoint. On both sides of shared edges it reproduces a
linear ramp to within one code across one chart pixel at 1280 by 720. This
does not bound actual radiance gradients or camera motion. Two separate
1 mm walls at levels four and eight stay closed at 63 positions each, with
exact weights on both exposed sides. A point-contact control has independent
IDs on the disconnected sides.

## Medial row comparison

The West contact subgroup sits in a 0.6 m channel. Nearly all its original
support was on edges. The separate `--medial` screen applies one rule to all
charts. From each outer edge find the nearest blocker along the inward axis.
Merge adjacent runs with the same blocker distance. If no regular row lies
strictly between them, place sites halfway across, at existing longitudinal
grid coordinates strictly within that run. Seven runs add 34 sites, three
each on Step's two X faces, 22 on West +X and six on Bench −Y. Four short
bench spans and one further sub-micrometre SDK Step span contain no interior
longitudinal grid coordinate. There is no extra site in those spans.

| State | Active scene | Rays | Triangles | Packed bytes | Queries | Triangle tests | Shared edges |
|---|---:|---:|---:|---:|---:|---:|---:|
| SDK sealed | 6,130 | 1,029,840 | 2,538 | 50,916 | 22,267 | 90,908 | 3,498 |
| SDK open | 6,134 | 1,030,512 | 1,844 | 37,192 | 16,141 | 67,375 | 2,521 |
| Authored sealed | 6,152 | 1,033,536 | 2,286 | 45,812 | 20,087 | 95,009 | 3,166 |
| Authored open | 6,156 | 1,034,208 | 1,592 | 32,056 | 13,961 | 61,872 | 2,189 |

The same geometry checks pass, with 15 sealed and 13 open slots borrowed
across pairs. Maximum bin count and span are unchanged. In a separate check
of the original lit, unique U5 poses, 4,293 sealed and 196 open probes used
changed charts. Both variants retained all these probes with nonnegative
authored-coordinate weights. The largest difference in a weight from reading
FP32 positions was below 0.0000014. The new sites carry 28.6563 of the 56
total weights in the West subgroup. These probes are development data.

## One-sided trace origins

[localmesh_origins.py](../../../../tools/gi-production/verify/comparison/unity/localmesh_origins.py)
accepts an SDK chart and returns one FP32 coordinate pair per vertex in
`m.sites` order. Simply casting the reference offsets brought 23 sealed and
25 open positions back onto a blocker or chart boundary, including ten
on closed blockers in each state. The SDK check tries four quadrants and
four axes. An offset lost to rounding takes one representable step on that
axis. Accept only a point strictly inside the chart and strictly outside
every closed footprint. Recheck the final stored point against all incident
cells. Each edge together with the point forms a triangle. Along with the
already certified cell these cover the convex hull swept to that point.
Exact rational tests reject positive overlap with any solid. A channel
between adjacent FP32 values correctly fails. The point-contact test requires
separate origins.

Both variants need 618 shifted positions sealed and 490 open. If retained
separately, all UV pairs take an additional 12,496 and 9,168 bytes for the
ordinary SDK meshes or 12,768 and 9,440 with the medial rows. Even the
largest combined pair of index and origin arrays uses 63,684 bytes for
one state. Simultaneous states, CPU construction scratch, transport data
and GPU copies are separate costs. These checks establish visibility only
in the lifted chart plane. The implementation still has to preserve the
exact world origin, remap donor lookups, test through-solid transport,
measure actual lighting and charge lookup work on the target hardware.

## Packed directory digests

The commands print the full SHA-256 values after slot assignment. Prefixes
below identify the tested bytes.

| State | Ordinary | Medial |
|---|---|---|
| SDK sealed | `bdae47818f1122e5` | `72dae9b1362579f1` |
| SDK open | `fa942d70d28f3b7e` | `993a29fe39c53cfa` |
| Authored sealed | `cf2f8d3922c2cfa7` | `0a1b3f8fe47aab13` |
| Authored open | `5fcd7f809b56c39c` | `d853809aa40817e1` |

## Snapping and legal edge flips

The [integrated edge audit](local-edges.md) found steep gradients even on
continuous surfaces. The first correction projects a free grid site onto a
unique visible footprint edge if the normal distance is strictly below
one sixteenth of the regular spacing on that axis. It leaves all corners,
boundary vertices, medial sites and ambiguous cases in place. The projected
point subdivides the original constraint and keeps its slot. The comparison
against the archived lattice checks the original position of that slot.
There are 49 relocations sealed and 37 open. Both 9.23 mm Atrium and 10 mm
Plinth separations qualify. FootLeft's nearby vertices project past an edge
endpoint and stay in place.

The next screen changes the connectivity of the snapped mesh. Consider
interior edges in increasing vertex-pair order. Only strictly convex pairs
of adjacent triangles with a positive integer incircle determinant exchange
diagonals. Recheck the surrounding edges after each flip. An independent
walk of the final faces verifies orientation, constraints, adjacency and
nonpositive incircle tests at every interior edge. Exact area, footprint
exclusion, packed lookup, span, ownership and visibility checks still apply.
The control verifies identical bytes on a cocircular square grid. Both
versions pass the two 1 mm dividers and an additional near-grid 1 mm wall
with a perpendicular crossing and an ambiguous corner.

```powershell
python -B tools/gi-production/verify/comparison/unity/localmesh.py --medial --snap
python -B tools/gi-production/verify/comparison/unity/localmesh.py --medial --snap --flip
```

| State | Flips | Triangles | Constraints | Bytes before / after | Worst bin before / after | Queries | Tests before / after |
|---|---:|---:|---:|---:|---:|---:|---:|
| SDK sealed | 21 | 2,489 | 667 | 50,460 / 50,468 | 19 / 18 | 21,777 | 88,705 / 88,641 |
| SDK open | 19 | 1,807 | 527 | 36,852 / 36,864 | 19 / 19 | 15,771 | 65,816 / 65,863 |
| Authored sealed | 18 | 2,237 | 575 | 45,360 / 45,348 | 19 / 19 | 19,597 | 92,694 / 92,538 |
| Authored open | 16 | 1,555 | 435 | 31,716 / 31,712 | 19 / 19 | 13,591 | 60,389 / 60,273 |

Every nominal vertex position and slot matches the snapped run. The SDK
counts stay at 6,130 and 6,134 sites. The original inward displacement rule
uses incident edge lengths, so changing connectivity shifts one trace
origin in each state. The largest coordinate change at Atrium slot 419
is 2.206 micrometres rounded up. Strict FP32 support passes on all
vertices. With the 12,768 and 9,440 UV bytes, flipped geometry uses
63,236 and 46,304 bytes respectively. The [private installer](../../../../tools/gi-production/local_incident.py)
pins both full directory and position hashes, rejects mixed states and
includes two 32-byte world geometry keys. Total immutable input payload for
the flipped pair is 109,604 bytes before any copies or shader-specific data.
The snapped SDK directory digests begin `f174d24f6eb9ed63` and
`d21285f96067da68`. The flipped ones begin `f863e8ea3bc32005` and
`bdac26909e59f1b7` in the same order.

On the sealed Atrium floor ten flips increase the minimum triangle angle
from 1.146° to 1.270° and the smallest altitude from 8.417 to 12.784 mm.
Around FootLeft slot 419 the minimum angle rises from 1.895° to 8.505° and
the minimum altitude from 8.417 to 116.377 mm. The prior 13.846 mm triangle
is gone. Projecting the same camera rays onto the floor and using the
packed CPU lookup gives the following slot weights for the named pixel
and the row below.

| Tour tick and pixel | Snapped | Flipped |
|---|---:|---:|
| 59 at (719, 491) | 0 → 0.70435 | 0.69819 → 0.70435 |
| 69 at (711, 497) | 0 → 0.72124 | 0.71598 → 0.72124 |

These weights predict lower sensitivity at the two disputed pairs. The
same 4,489 touched U5 probes retain valid containing cells. A replay of
the actual lighting and moving raster output must still establish the
two-code smooth-surface criterion. The CPU geometry screen alone cannot
establish image quality, timing or arbitrary-mesh support.
