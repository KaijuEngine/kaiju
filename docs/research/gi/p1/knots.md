# Redistributing existing chart knots

**Reject before lighting.** The bench needs more intervals than its chart carries. The Atrium cannot satisfy the spacing limit even with the mathematically best distribution of knots. The regular triangle boundary inset also creates blocked interpolation paths after remapping.

## CPU screen before construction

Use the [cut geometry](cuts.md), both states, original quad bounds and unchanged subdivisions. Keep only interior footprint coordinates where occupancy differs over a positive-length interval across the exposed union boundary. Omit edges inside already covered areas. Allocate one interval between each pair of required coordinates. Divide the currently longest interval family equally into one more part until n intervals are assigned, breaking ties by increasing coordinate. Store the lower coordinate and inverse width for each interval and each upper bound in FP32. Count all charts even if the ordinary uniform map could omit its entry.

Reject if the mandatory count exceeds n, the widest exposed span exceeds twice the ordinary spacing, any thin blocker disappears, or the total side table exceeds 64 KiB. Test a lower bound allowing each wholly covered span only one interval. Count intervals below one eighth of ordinary spacing as slivers for reporting only. Measure world-space aspect ratio over exposed rectangles, old exposed grid positions displaced, and opposite-side support risks. Give independent axis warps the benefit of access to both original triangles. Any stricter requirement to preserve the original diagonal can only reduce feasibility. Test paired 1 mm walls independently. Use the [archived lighting controls](unity-walks.md) only if the geometry passes. No renderer build or device run.

## Two independent obstructions

The same failures occurred with exact authored coordinates and rebased FP32 geometry, both sealed and open.

* The negative Y side of **Bench** spans x = 0.78 to 2.98 m. The two feet require cuts at x = 1.00, 1.12, 2.64 and 2.76. The resulting five intervals cannot fit a four-subdivision axis. The 1.52 m middle span exceeds twice the ordinary 0.55 m step, so preserving spacing needs at least six intervals.
* On the positive Y side of **Atrium**, the mandatory x coordinates are −4, −1.45, −1.2, −0.45, 1, 1.12, 1.2, 2.64, 2.76 and 4 m. Each visible span needs at least its length divided by 16/13 m, rounded up. The respective interval counts 3, 1, 1, 2, 1, 1, 2, 1 and 2 sum to 14 against 13 available.

I separately enumerated all possible maximum interval sizes by dividing each visible span by one through n. The smallest size that can cover all mandatory spans at level 13 is 1.24 m, or 2.015× ordinary spacing. Neither tie-breaking nor a different greedy algorithm can meet the 2× requirement here.

## Secondary checks on mappable charts

All figures below omit the unmappable bench unless explicitly stated. The test preserves each state independently. The edge census counts mandatory interior cuts, including the bench. For each exposed rectangle I independently tested the original blocker footprints, including overlapped boundaries. No open rectangle straddled a blocked area. The new coordinate sets themselves preserve both 1 mm dividers at level eight and correctly reject the same pair at level four.

| Coordinates / state | Mapped / affected | Interior cuts | Exposed rectangles | Slivers | Worst aspect | Unequal normalized axes |
|---|---:|---:|---:|---:|---:|---:|
| Authored sealed | 12 / 13 | 54 | 951 | 0 | 25.83 | 11 |
| Authored open | 10 / 11 | 48 | 652 | 0 | 25.83 | 9 |
| SDK sealed | 16 / 17 | 62 | 1,068 | 3 | 6,408,896 | 16 |
| SDK open | 14 / 15 | 56 | 769 | 3 | 6,408,897 | 14 |

The three SDK slivers are approximately 0.119 µm wide at the top of Step and both Z faces of EastPier. These tiny gaps arise from the separately converted vertices and placements. The authored case avoids them but still fails on Bench and Atrium. Independent axis warps alter the physical edge that maps onto the chart diagonal. A lookup restricted to the original rasterized triangle could address the wrong side of that edge.

Among canonical SDK grid sites with unburied origins, 1,247 of 1,407 moved in the sealed geometry and 911 of 1,015 moved when open. Movement here means the old coordinates have no new grid vertex within one millionth of ordinary spacing on both axes. For 754 and 600 positions respectively even the nearest knot is more than a quarter of a step away in at least one axis. These are geometry counts, without assigning a visual error to displacement.

### Visibility

I gave the lookup access to both triangles. On each triangle, map the current inset barycentric origins through the new coordinates. For each exposed microtriangle, test three segments from its centroid to the tap origins and include the opposite origin of every shared diagonal sample. Report a crossing once per tap if either segment enters the interior of a footprint.

| Coordinates / state | Exposed triangles | Primary crossings | Either origin | Either after shrinking each footprint by 1 µm per side |
|---|---:|---:|---:|---:|
| Authored sealed | 1,902 | 75 | 89 | 89 |
| Authored open | 1,304 | 57 | 71 | 71 |
| SDK sealed | 2,136 | 76 | 90 | 89 |
| SDK open | 1,538 | 58 | 72 | 71 |

The shrink is a sensitivity test only. West and VaultFloor had 13 and five crossed segments in each case. Matching the cell edges to the footprint does not fix the transport origins or ensure each receiver can use both copies of a seam average. This is a geometric failure. No brightness or visual result was inferred.

## Cost and replay

The proposed inverse table takes 11,832 bytes per state and 23,664 bytes for both. It includes all 138 quad directory entries at four bytes each, two axes per quad and one FP32 lower coordinate and inverse width per interval plus an upper endpoint per axis. The screen adds no transport sites. With 6,228 existing sites at 168 directions, a redistribution would still request 1,046,304 rays per build. The failed geometry screen stopped before transport, U5 lighting or rendering.

The [replay](../../../../tools/gi-production/verify/comparison/unity/knots.py) uses the same dependencies as [U5](unity-walks.md) and the [archived fields](resume-contacts.zip). It verifies inverse mappings at every interval midpoint, thin-divider rejection, preservation of footprint coverage and agreement between two lower-bound calculations. The rejection is a measured outcome of a successful replay.

```powershell
python -B tools/gi-production/verify/comparison/unity/knots.py
```
