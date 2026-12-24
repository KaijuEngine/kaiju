# Partial coplanar joints in the Gallery

## First trial — reject before rendering

The joined field passes the geometry check but changes the light field far
from the seams. Changing sampling origins and donor triangles changes later
orders of transport. Deferring only the final average cannot isolate that
change.

I compared all 6,228 published RGB slots at the 19 CPU keys against the
finite-edge control. For a conservative lower bound I also excluded every
slot owned by any object participating in a join, including all its other
faces. I checked the remaining owners and their packed charts against
finite. Values below are absolute channel differences after FP32 decoding.

| Keys | All changed slots per key | Changed on other objects | Peak on other objects |
|---|---:|---:|---|
| 15 powered sealed | 2,372 | 2,040 / 5,572 | .00623029 at 120, Soffit face 28, slot 991 |
| Open 1041 | 4,532 | 3,632 / 5,038 | .00504817, VaultFloor face 150, slot 4497 |
| Blackout 325, 328, 360 | 0 | 0 / 5,572 | 0 |

All paired values did agree on every key. That test alone would miss
the regression. The lighting files were `gi-localfinite.jsonl` and
`gi-localjoint.jsonl` with SHA-256 prefixes `773bf9060045` and
`894eeb00448e`.

## Independent geometric checks

I audited the [candidate](../../../../tools/gi-production/verify/comparison/unity/local_joint.py)
from the archived scene and field levels. I contributed the earlier
finite-origin option and the private local lookup shader. Other agents
implemented the joint geometry and field integration. The
[checker](../../../../tools/gi-production/verify/comparison/unity/local_joint_check.py)
reads the candidate's packed cells and the actual proposed trace origins.
It derives expected contacts independently from decimal vertices,
transforms, finish and outward normal. Both the placed and rebased FP32
boxes confirm adjacency. The two EastPier/Lintel edges overlap by
0.119209 µm after rounding. The authored equality and unobstructed
overlap strip permit keeping each SDK edge at its own coordinate here.
No gap is bridged.

* Both layouts have four exposed pier-to-lintel joins over authored
  y = 2.9–4 m. Each has six identical breakpoints on both sides. Lifting
  Partition exposes one more, EastPier.+x to Soffit.+x over z = −2.675
  to −2.325 m with five knots. A knot on each side and exactly one
  edge between consecutive knots ensure a common linear trace when
  endpoint values agree.
* Four more sealed contacts between Partition and the two Vault walls
  remain **unsupported**. At z = ±3 m the adjoining floor or ceiling
  obstructs the opposite sample from parts of the incident triangles.
  Forcing those joins yielded 22 blocked triangle and origin combinations.
  The candidate correctly declined the whole intervals.
* The check cancels the positively oriented triangle boundaries against
  the exposed rectangles obtained by partitioning the chart on every
  global box edge. Equal signed area alone could conceal a gap and an
  overlap. It checks all bounding-box bins, slot ownership and direct
  paths between partners. It clips the convex hull of each incident
  triangle and each candidate origin to every projected blocker using
  exact rational coordinates. Both lifted and surface planes passed.
  Analytic controls include a 1 mm divider, a terminal corner where
  the two origins can see each other but a triangle cannot see both,
  and an equal-area overlap and hole.

| Original joint build | Sealed | Open |
|---|---:|---:|
| Accepted pairs | 24 | 29 |
| Swept triangles, own + opposite | 108 + 108 | 144 + 144 |
| Packed triangles | 2,717 | 2,103 |
| Maximum candidates | 18 | 19 |
| Active / allocated slots | 6,126 / 6,228 | 6,124 / 6,228 |
| Chart directory | 55,116 B | 43,044 B |
| Losslessly packed origins | 3,900 B | 3,048 B |
| Total with key, pairs and publication indices | 59,288 B | 46,414 B |

Reconstructed tables, rows and pairs matched both stored payloads byte
for byte. Their length-prefixed SHA-256 digests start with
`d4d0c9856c52` and `c2cf6d8c60e8`. The geometric check covers the
two fixed SDK layouts. Raster error, donor dynamics, cost and arbitrary
edits require separate tests.

```powershell
$check = "tools/gi-production/verify/comparison/unity/local_joint_check.py"
python -B $check --lights docs/research/gi/p1/resume-finite.zip docs/research/gi/p1/resume-joint.zip
```

This reconstructs the geometry and requires reproduction of the
out-of-support changes. The original check also used `--assets` with
the temporary export to compare tables, trace rows and pairs.

## Correction — separate the display and transport

The [display split](../../../../tools/gi-production/verify/comparison/unity/local_display.py)
keeps the finite geometry for tracing. Each side of a join now evaluates
its original boundary value from the existing slot or two bracketing
slots. The two sides read the same spare destination containing the mean.
The only intervening knots are the existing breakpoints and contact
ends. This handles a T-junction without extrapolating either side or
overwriting an input.

I reconstructed the uncut triangular lattices from their regular
barycentric subdivisions, including both independent inset origins on
each diagonal. I compared the other faces to their finite cut charts.
No participating regular chart reaches the padding threshold of seven
subdivisions. I checked all source pairs directly and swept each origin,
including the second diagonal origin, against both sides' incident
triangles. No supported join failed. The four occluded joints remain
excluded. Every new triangle stays inside a single old triangle, and
every vertex outside the knots retains its old routing or diagonal twin.
All unaffected cut charts are byte-identical.

| Display-only geometry | Sealed | Open |
|---|---:|---:|
| Shared destinations from unused finite slots | 24 | 29 |
| Swept triangle and origin combinations per plane | 331 | 406 |
| Old triangle shapes retained on participating charts | 344 | 406 |
| Children of split triangles | 32 | 38 |
| Triangles using a shared destination | 65 | 80 |
| Max candidates | 18 | 19 |
| Finite table + compressed origins | 50,468 + 3,556 B | 36,864 + 2,604 B |
| Patch + map | 4,868 + 432 B | 6,266 + 522 B |
| Total including 32 B key and 16 B map reference | 59,372 B | 46,304 B |
| Reconstructed display table | 55,132 B | 42,984 B |

I decoded both stored patches independently and compared their bytes
with the regenerated tables. The finite geometry keys, origin rows and
publication recipes matched. The reconstructed directories start with
SHA-256 `7c1ccbd9bab5` and `7666fe0371bc`. The retained data and the
reconstructed upload directory are separate charges. Scratch, field and
GPU allocations still belong in the full memory ledger.

The spare-slot and patch approach stays within both limits here. If a
different state exceeds either limit, exclude unsupported joins before
publication. A narrower display implementation could split individual
boundary triangles in the original lookup and store only the ordered
edge intervals and source weights. That would need separate checks on
bin occupancy, shader cost and arithmetic. Merging near coordinates or
renormalizing after an occluded tap would invalidate the visibility
proof.

**CPU publication passes.** I reran the check against the archived
[finite](resume-finite.zip) and [corrected](resume-display.zip) fields.
At all 19 keys all 118,332 RGB triples agreed bit for bit with a fresh
FP32 recomputation from finite. The diagonal twins agreed. Exactly 24
slots changed per powered sealed key, 29 on the open key, and none
during blackout. No original transport slot changed. The display JSONL
SHA-256 starts with `863c3cfac066`.

```powershell
python -B tools/gi-production/verify/comparison/unity/local_joint_check.py --display --lights docs/research/gi/p1/resume-finite.zip docs/research/gi/p1/resume-display.zip
```

This verifies published samples. Moving regular quads to the local
shader changes floating-point interpolation order even on unsplit
triangles. The CPU result alone cannot establish pixel equality away
from the joins.

## Windows moving replay

**The disputed joints pass the two-code check.** Both isolated jumps
that measured three codes in finite fell to zero. On the full replay
no stable crossing between different objects on a common plane, with
the same normal and finish, exceeded two codes where both R8 and off
were smooth in that arm. As in [the earlier review](local-edges.md),
stability requires each pixel to retain its own surface at four offsets
of ±1/32 pixel. This screen counts zero response as well.

| Horizontal pair, left center | Combined finite → display | Isolated finite → display |
|---|---:|---:|
| Tour 10 (762, 0) | 0 → 0 | 1 → 1 |
| Tour 10 (489, 72) | 0 → 0 | 3 → 0 |
| Tour 294 (938, 2) | 1 → 0 | 3 → 0 |

All 1,542 PNGs completed the R8 replay. All 514 off images matched.
The 107 unlit poses stayed dark and all tested matte, metal, relight,
door repeat and tour return controls passed. The three isolated black
pixels at tour 24, 58 and 304 persist relative to R8. The stable
single-face peaks remain 5 combined / 7 isolated codes on the door
and 7 / 9 touring. Raw 23 / 54 tour peaks cross depth boundaries.
The door wedge at (523, 621) still measures 1 / 0.

| Arm where R8 gap ≤2 | Gaps above 2 | Above 10 | Frames above 10 |
|---|---:|---:|---:|
| Door combined | 248,800 | 0 | 0 |
| Door isolated | 400,960 | 0 | 0 |
| Tour combined | 2,007,715 | 1,643 | 172 |
| Tour isolated | 3,373,867 | 3,482 | 213 |

### Pixel changes against finite

For each changed pixel I intersected its center ray with the placed
SDK boxes and tested the nearest face against the 65 / 80 triangles
using new slots. I repeated outside hits at ±1/32 pixel in x and y.
Counts include repeats. “Outside” means the analytical center was
outside. “Still outside” also excludes any match at the four offsets.

| Arm | Changed pixels | Peak channel Δ | Outside | Still outside | Peak outside |
|---|---:|---:|---:|---:|---:|
| Door combined | 191,440 | 1 | 0 | 0 | 0 |
| Door isolated | 508,880 | 2 | 0 | 0 | 0 |
| Tour combined | 1,047,771 | 1 | 54 | 52 | 1 |
| Tour isolated | 3,058,661 | 3 | 260 | 249 | 1 |

**Literal raster equality away from the edits fails.** The remaining
one-code changes are consistent with switching the regular quads to
the local interpolation shader. The analytical attribution and
the exact field replay do not isolate shader rounding from hardware
rasterization. There was no larger difference outside the tested
triangle footprints. This is Windows 720p evidence only.

```powershell
python -B tools/gi-production/verify/local_edges.py --root .cache/gi-display-proof
python -B tools/gi-production/verify/comparison/unity/local_joint_check.py --display --images .cache/gi-finite-proof .cache/gi-display-proof
```
