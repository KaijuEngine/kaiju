# Borrowing an exposed vertex value

**Reject before integration.** No one existing exposed site on the VaultFloor quad has a clear path to all the receivers served by any one of its four buried taps. The 34 local floor predictions cannot change with this rule. West improves, while the reliable open-door set stays unchanged.

## CPU diagnostic frozen before scoring

Follow [CURRENT](../CURRENT.md), using the [archived contact fields](resume-contacts.zip), [U5 samples](unity-linear.zip), [fresh walks](unity-walks.md) and [shared chart geometry](continuous.md). Test one replacement rule for display only. Keep the original triangle receiver, interpolation, output lighting, normal transport and grid unchanged. No tuning, runtime integration or timing trial.

* For each buried vertex, unite the incident triangles on both sides of the source quad diagonal. Use the nearest exposed candidate on that same quad that clears each exposed cell for both of the candidate's inset transport origins. Order by squared distance in chart metres then site ID, with at most 210 sites per query. Use geometry only. Disallow any possible borrowed padding destination as a source. Copy a complete original value, once, to both diagonal copies. Store at most one 16-bit index per site.
* Use the existing conservative supporting-plane test on every foreign box. A shared exterior plane separating the entire support is sufficient. Otherwise require the donor outside every half-space through which a receiver could be exposed. Skip a cell wholly inside a solid at lifted receiver height. Leave unsupported sites unchanged.
* Challenge the clearance result with independent finite witnesses. In every incident cell sample barycentric coordinates (1/3,1/3,1/3) and the three permutations of (.98,.01,.01). Ignore points on or inside a foreign solid. An open-interior intersection to either donor origin at any exposed witness disproves eligibility. Passing those samples alone cannot prove eligibility. Check actual U5 samples, the old wedge, the WestPier pairs and an independent 1 mm divider. Count possible unsupported replacements separately.
* Require improved error on both U5 contact groups and both reliable groups, exact sealed and blackout controls, no additional blocked weight, and no new edge exceeding two display codes on smooth inputs. Inspect the prior door 41 controls and the new tour 324 pair (558→559,136) and tour 149 pair (743→744,112). For any site whose entire candidate pool is eliminated by exposed witnesses, report the best attainable change as zero before proposing GPU work. Do not substitute another frame's lighting.

## Eligibility bound

The Gallery has 6,228 stored sites per state. The 23 closed boxes are the only blockers. The [CPU replay](../../../../tools/gi-production/verify/comparison/unity/borrow.py) groups both sides of each diagonal, tests 7,189 candidate and destination pairs per state and checks both possible source origins. A full 16-bit identity or replacement table takes 12,456 bytes per state. No chart changes or additional transport rays were needed.

| State | Buried sites | With exposed incident cells | Certified replacements | Unsupported on exposed cells | Unsupported among all buried |
|---|---:|---:|---:|---:|---:|
| Sealed | 666 | 79 | 59 | 20 / 79 | 607 / 666 |
| Open | 576 | 79 | 65 | 14 / 79 | 511 / 576 |

All independent 1 mm divider, coverage, paired-origin and dark checks passed. Neither the 28-view sample positions nor the independent cell witnesses showed a blocked replacement. The 37 potential padding destinations per state are buried and excluded from the source pool. I initially referenced the wrong column for the West sample mask, producing an empty group. I corrected it to world z, added a nonempty check and repeated the scoring.

The four frozen probes per cell left 72 sites per state with at least one potentially clear donor. I challenged unresolved cases with additional points 10 µm outside the intersecting box faces. I intersected the offset plane with the cell and took the midpoint of the segment clipped to the other four box sides. This reduced the upper bound to 70 sites. Passing witnesses alone does not establish safety.

### Why the floor cannot improve

At level 6 the paired floor triangles have 56 stored sites and 49 distinct chart positions. Three distinct positions are buried, one of them a diagonal pair. The remaining 46 form the candidate pool. Two visibly exposed positions suffice to disprove *every* candidate for each buried location. I also verified this with points backed off up to 1 mm from the crossing plane and a Control box shrunk inward by 5 µm on all sides. The table gives world (x,z) in metres at the lifted floor height. Each position has positive barycentric weight at the indicated destination. The two sets of excluded candidates can overlap.

| Buried site | First receiver | Second receiver | Candidates blocked separately | Union |
|---|---|---|---:|---:|
| 4451 and 4494 | (5.533333, 0.333333) | (5.695, −0.99) | 21 and 25 | 46 |
| 4457 | (5.533333, 0.333333) | (5.224750, −0.901) | 21 and 25 | 46 |
| 4495 | (5.705, −0.98) | (5.975250, 0.101) | 25 and 25 | 46 |

The witnesses exclude these sources by positive-length intersections with Control alone. This rules out a more permissive search over the same candidates even with perfect visibility classification. A single replacement serves incompatible sides of the same solid.

## Archived sample results

Entries are CPU-predicted normalized absolute Y error / energy against the order-16 walks. The middle column uses the corrected two-origin [continuous diagnostic](continuous.md). The new rule changed a source index on 173 of 26,243 sampled records, including 162 reliable tour records. Changed indices can read identical values.

| Group | Original | Continuous | Borrow |
|---|---:|---:|---:|
| Tour, 11,404 | 3.62% / 98.71% | 3.23% / 99.30% | 3.21% / 99.32% |
| Open, 6,498 | 5.97% / 96.81% | 4.51% / 98.31% | 5.97% / 96.81% |
| West, 56 | 28.56% / 71.65% | 9.25% / 102.87% | 6.99% / 104.13% |
| VaultFloor, 34 | 60.28% / 39.72% | 30.35% / 70.49% | 60.28% / 39.72% |

On West 47 points improved, five worsened and four were unchanged. All eight dark views remained exactly black in added RGB. Neither the 34 floor contact points nor any of the 6,498 reliable open points has a buried contribution with a feasible replacement.

## Image inspection

I inspected the saved continuous render of the door at 41 and the tour at 324 and 149. The floor has a large dark triangular region extending toward the camera from Control's front edge. At (523,621) and (523,622) the continuous output differs by only two codes. Borrowing keeps the baseline interpolation at that pair, at (523,635) and (524,635), at (540,644), and also at (660,650), (720,660) and (760,680) in the broader floor region. The calibrated predicted Y values for those last three remain 0.01463, 0.01926 and 0.02786. The two Plinth samples at 160 are unchanged.

Both WestPier pairs fall on the same x = −1.2 face. The off RGB values are identical within each pair. At tick 324 the original shared red codes 127→126 became 127→172 in the continuous render. At 149 they went from 124→123 to 124→168. The positions are 72.5 mm and 21.2 mm apart in the world. Borrowing would replace 2933 with 2928 only at the second pixel of each pair, at weights 0.18312 and 0.00839 respectively. The U5 archive contains no field for these ticks. The regular-game edge with this rule remains unmeasured. The floor failure already ends this trial.

## Reproduce

Run from the repository root with the [U5 Python dependencies](unity-walks.md). The second form reads the regular R8 and continuous PNG controls from a local cache.

```powershell
python -B tools/gi-production/verify/comparison/unity/borrow.py
python -B tools/gi-production/verify/comparison/unity/borrow.py --proof .cache
```

The packed little-endian index SHA-256 values are `fb64fc204d1581e8b99c3bb79659eb9d4cdab2201d3d44638d52e6697acd1fa8` sealed and `5fda96c2dbcd0e7e51cabf8bf298ac2e58de7df956f8faf8af134797a19817aa` open. I implemented the previous CPU mask and weight comparisons as well as this diagnostic. No field export, engine change, device or timing run entered this test.
