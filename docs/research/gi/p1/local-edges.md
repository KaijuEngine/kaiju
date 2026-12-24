# Local mesh image replay

**[Finite footprint distances](#finite-footprint-distances) repaired the
20-code lintel example.** Two other coplanar seams still reached three
isolated codes. The strict two-code check remains open.

**Reject the original, snapped and edge-flipped trials.** The later
[connectivity change](#edge-flipped-charts) reduced the FootLeft problem
but left a 20-code isolated jump across coplanar plaster where paired
walks found essentially equal light. The earlier correction reduced new black samples from 399
to three, but the floor beside FootLeft still changes by 17 combined codes
and 26 isolated codes across adjacent pixels with smooth R8 and off inputs.
The two-code check remains open.

In the first integrated trial, the old dark wedge disappeared in
the open doorway, and the two steep WestPier examples improved. The camera
tour still has 399 newly black isolated pixels across 160 frames. Even
excluding black pixels and changes of surface, the new image has sharp
gradients beside the bench and monolith.

I implemented the private Studio shader and chart packing and wrote this
image replay. This is an implementation check. Independent review of the
geometry, reference and images is still required for qualification.

## Replay

Use Python, NumPy, OpenCV and Pillow from the repository root. The first
command needs the complete raw 720p captures in `.cache/gi-bary8-images`
and `.cache/gi-local-proof`. The second uses the strict solver's original
field export and verifies both mesh digests before locating the taps.
The third exercises the CPU lookup and the thin-wall correction control.

```powershell
python -B tools/gi-production/verify/local_edges.py
python -B tools/gi-production/verify/local_edges.py --first-weights .cache/gi-localstrict.jsonl
python -B tools/gi-production/local_cook.py
python -B tools/gi-production/verify/local_edges.py --root .cache/gi-snap-proof
python -B tools/gi-production/verify/local_edges.py --snap-weights .cache/gi-localsnap.jsonl
```

[The replay](../../../../tools/gi-production/verify/local_edges.py) compares
horizontal and vertical neighbors in each arm separately. The gap is the
largest absolute RGB difference in 8-bit codes. An R8 pair is smooth if
all three channels differ by at most two. The additional `+off` ranking
requires this in the off image too. The same-plane ranking examines every
remaining gap above ten with positive isolated response at both endpoints.
It intersects pixel-center rays with the authored boxes and requires the
same object, axis and side. Near contact edges this is an estimate. Raster
coverage and interpolants can differ from an ideal ray on either side.
The JSON RGB rows give off, R8 and local in that order. An extra
`stable` ranking searches all gaps above two with nonzero isolated
response on both sides, smooth off and R8, and the same projected box
side at both centers and each center's four diagonal offsets of ±1/32
pixel in each axis. This helps flag uncertain surface assignments.

## First integrated trial

All 514 off PNGs matched byte for byte. Shared equaled off and isolated
was black at all 71 sealed and 36 blackout frames. Both active arms changed
in every one of the 80 open and 327 lit tour frames. All repeated door
states and three loop returns matched. The 140,066 metal samples stayed
within one code of off with black isolated light. All 2,108,571 matte
samples increased in red and had positive isolated response. The logs and
PNG sets passed the sampler, state and 720p checks. The scan includes
1,542 PNGs per build, counting identical door poses at their actual frequency.

## Original problems

| Neighbor pair | Combined R8 → local | Isolated R8 → local |
|---|---:|---:|
| Door 41 (523,621) ↓ | 1 → 1 | 1 → 0 |
| Door 41 (523,635) → | 1 → 0 | 2 → 0 |
| Tour 160 (1030,495) → | 0 → 1 | 0 → 4 |
| Tour 324 (558,136) → | 2 → 2 | 3 → 3 |
| Tour 149 (743,112) → | 1 → 1 | 2 → 1 |

The floor below Control is continuous in the reviewed view. At y = 675
and x = 565, 620, 660, 725, 780 and 830, combined red now reads
168, 167, 166, 164, 164, 163. The [earlier wedge](star-audit.md) reached
122 in the middle. The local isolated row reads 145, 143, 142, 140,
140, 138. The original tour 160 horizontal pair misses the stronger
vertical transition directly above it.

## New edges

| R8 smooth in the same arm | New gaps above 2 | Above 10 | Frames above 10 | Largest gap |
|---|---:|---:|---:|---:|
| Door combined | 254,720 | 2,720 | 80 | 24 |
| Door isolated | 402,720 | 5,680 | 80 | 37 |
| Tour combined | 1,986,262 | 3,742 | 225 | 90 |
| Tour isolated | 3,364,591 | 12,435 | 234 | 212 |

These counts include texture and visibility boundaries. At tour 265,
(1130,545) ↓, off red was 99 on both pixels. R8 combined went from 162
to 164 and local from 99 to 189. The upper ray passes 1.6 μm above the
foot of WestPier. At tour 136, (131,166) →, R8 isolated red went from
175 to 174 and local from 212 to zero. The second ray lies 8.3 μm inside
the WestPier side of the West contact. A small black dot is also visible
at tour 149 (468,2), on the Soffit side of its WestPier contact.

The count of newly black samples requires all local isolated channels zero
and at least one R8 channel above two. There were none in the doorway.
Tour 104 alone accounts for 109, a contiguous line from x = 193 to 301 at
y = 421. Analytic rays strike the metal monolith roughly 1 μm above the
plinth, while R8 has a lit response. These observations are consistent
with the rasterizer covering one face and its interpolated point lying
just inside the blocked footprint. They do not identify the winning
primitive with certainty.

### Positive lighting on the same projected plane

The following pairs also pass the off smoothness filter. The table
shows red codes for comparison.

| Plane and arm | Tick and neighbor | R8 | Local |
|---|---|---:|---:|
| Atrium door combined | 41 (63,579) ↓ | 98 → 96 | 121 → 97 |
| Atrium door isolated | 41 (74,573) ↓ | 47 → 48 | 84 → 48 |
| Plinth tour combined | 57 (405,384) ↓ | 175 → 174 | 193 → 173 |
| Plinth tour isolated | 105 (329,409) ↓ | 133 → 134 | 182 → 134 |
| Atrium tour combined | 59 (719,491) ↓ | 134 → 132 | 134 → 117 |
| Atrium tour isolated | 69 (711,497) ↓ | 99 → 98 | 99 → 73 |

At tour 105 the maximum gap is 49 in green (150 → 101). The door's
37-code isolated maximum occurs at (72,574) ↓ with a four-code off gap.
The additional 14-code isolated EastPier pair at tour 30 (734,10) →
is within 0.2 μm of the lintel edge. Its attribution is uncertain.
Requiring stable projection at all ten subpixel positions still gives
Plinth peaks of 19 combined at 47 (426,381) ↓ and 46 isolated at 126
(331,422) ↓. The corresponding door peaks are 24 and 36.

The FootRight constraint at x = 2.76 m is only 9.23 mm from the next
Atrium sample. At the door combined pair, site 449 gains weight from
0.2163 to 0.9644, and reconstructed incident red falls from 0.11992
to 0.05601. On Plinth the x = −0.71 m monolith edge is 10 mm from
site 3619. At tour 105 its weight rises from 0.0022 to 0.9771. At
tour 160 (1030,494) ↓ it rises from 0.3842 to 0.9430 within **one**
triangle, with isolated red falling from 168 to 136. A crack-free
triangulation can still produce this visible slope.

Moving nearby free grid points onto the boundary could remove those
slivers. The FootLeft corner is a harder case. At tour 69 the corner
site 419 gains weight from zero to 0.7212. The nearby grid row is
13.85 mm away in z, yet both grid endpoints project beyond the short
footprint edge. A rule limited to perpendicular projections onto the
edge may leave this gradient intact.

## Correction control

The optional [shader](../../../../tools/gi-production/local_cook.py)
keeps the original single search of at most 19 cells. A containing
triangle still wins. On a miss only, it can use the nearest clamped
edge projection from that bin within 0.1 mm. This costs at most 57
segment projections with no adjacent-bin traversal or new storage.
In the CPU control, both sides of two parallel 1 mm dividers share
bins at levels 4 and 8. All 1,008 samples at 5 and 99 μm inside a
footprint used only the facing side. All 1,008 samples at 101 and
499 μm were refused. This checks the formula on the specified width.
It cannot certify arbitrary thinner or ambiguous geometry.

## Corrected Windows replay

The last two commands repeat the image and tap checks with the corrected
grid and bounded edge projection. All 1,542 PNGs were present again.
Off, dark, matte, metal, repeated poses and loop returns passed the same
checks. The six combined and isolated red samples below Control stayed
identical to the first trial. Both original door edge pairs stayed within
one combined code.

| R8 smooth in the same arm | New gaps above 2 | Above 10 | Frames above 10 | Largest gap | Stable plane peak |
|---|---:|---:|---:|---:|---:|
| Door combined | 248,880 | 0 | 0 | 5 | 5 |
| Door isolated | 395,760 | 0 | 0 | 7 | 7 |
| Tour combined | 1,985,045 | 2,553 | 193 | 23 | 17 |
| Tour isolated | 3,376,881 | 8,570 | 214 | 54 | 26 |

The global tour peaks at 71 (688,392) → and 28 (723,386) → cross
from North to EastPier. Those pairs span different depths. The largest
stable-plane slopes are still the two Atrium pairs at 59 and 69 in the
first trial table. Both lie on the tiled floor beside the left bench
support. At **both pairs**, the first and corrected geometry have the
same triangles (429,438,439) and (439,419,447), site coordinates and
weights to six decimals. Neither segment qualifies for the perpendicular
grid projection onto FootLeft. The rendered colors at the two peaks also
remained identical. This failure survives eliminating the black samples
and is consistent with a steep gradient in an intact chart.

At FootRight, site 449 moved onto x = 2.76 m. Its weight at the former
24-code pair now goes from 0.9882 to 0.9501, and combined red is 97 at
both pixels. At the remaining seven-code isolated pair, door 41
(69,581) ↓, both pixels use one triangle (449,474,450). The strict
field's interpolated incident red increases from 0.07236 to 0.08228
and isolated red from 55 to 62. Plinth 57 and 105 improved to one code
each at the former peaks. On 105, site 3619 moved onto x = −0.71 m,
and its weight changed from the original 0.0022 → 0.9771 to
0.9330 → 0.9365.

The three residual newly black pixels were already anomalous in the
off and R8 images. All occur at the lintel seam. Shifting the ideal
ray horizontally by 0.01 pixel changes its projected owner. Each lost
the same light in both trials. Their precise raster attribution remains
unverified.

| Tour pixel | Off red | R8 combined → corrected | R8 isolated → corrected |
|---|---:|---:|---:|
| 24 (740,108) | 142 | 143 → 142 | 3 → 0 |
| 58 (416,109) | 100 | 110 → 100 | 19 → 0 |
| 304 (863,109) | 167 | 174 → 167 | 36 → 0 |

The 109-pixel line on 104 and the black samples at the 136, 149 and 265
examples cleared. The isolated dot over the opening at 69 (696,79)
already had zero RGB in R8 and stayed black. Counts of newly black
samples alone cannot certify raster coverage. The retained gradient
failure rules out this correction even without attributing the three
uncertain samples.

## Edge-flipped charts

**The floor improved. The plaster seam still fails.** I checked the
third Windows capture against R8 using the same code. All 1,542 PNGs
were present and the off, dark, positive response, metal, matte and
return controls passed. The three anomalous isolated zeros at the lintel
remained. The raw maxima still crossed North to EastPier. The additional
stable-plane filter checks each object separately, so I also inspected
coplanar pairs across distinct objects with matching materials.

| Arm | New gaps above 2 | Above 10 | Frames above 10 | Peak | Stable single-object peak |
|---|---:|---:|---:|---:|---:|
| Door combined | 250,080 | 0 | 0 | 5 | 5 |
| Door isolated | 401,440 | 0 | 0 | 7 | 7 |
| Tour combined | 2,017,681 | 1,649 | 172 | 23 | 7 |
| Tour isolated | 3,395,285 | 5,132 | 214 | 54 | 9 |

At tour 59 the flipped triangle lets site 419 contribute 0.69819 on the
first pixel and 0.70436 on the second. At 69 the corresponding weights
are 0.71598 and 0.72124. The former 17 and 16 combined gaps fell to
two and three. For the latter pair the flipped isolated red is 77 → 74.
The independent walks below show a real negative slope at both contacts.

### Independent paired measurements

These are new pixel-center probes at the same two FootLeft pairs, the
remaining single-object peaks, a tied doorway peak and the plaster seam.
The [paired tracer](../../../../tools/gi-production/verify/comparison/unity/local_patch.py)
uses the [U5 diffuse assumptions](unity-walks.md), including bilinear
base-level Limestone at the hit. Each endpoint has 65,536 FP64 walks.
Seeds 20261223061 and 20261223062 each have 16 distinct repetition keys
with 2,048 paths per key. Both endpoints start from the same stream in
each key. Different stopping depths can change later random directions.
The archive contains 32 RGB means per endpoint through order 16. SE is
the sample standard deviation of the 32 paired Y differences divided by
√32. The last column divides the receiver texture out of each sample,
preserving donor textures. Its units differ from the main Y estimate.

| Pixel pair | First Y | Second Y | Difference | SE | Difference without receiver texture |
|---|---:|---:|---:|---:|---:|
| Door 41 (82,583) ↓ | .025760 | .028783 | +.003023 | .000229 | +.003219 |
| Door 41 (84,580) ↓ | .021273 | .024177 | +.002904 | .000175 | +.002408 |
| Door 41 (175,520) ↓ | .025259 | .022560 | −.002698 | .000231 | −.001520 |
| Tour 10 (762,0) → | .122162 | .122164 | +.000002 | .000523 | +.000002 |
| Tour 49 (1009,529) ↓ | .031240 | .033374 | +.002134 | .000257 | −.000269 |
| Tour 59 (719,491) ↓ | .026133 | .024496 | −.001638 | .000223 | −.002045 |
| Tour 69 (711,497) ↓ | .026294 | .025268 | −.001027 | .000208 | −.001533 |
| Tour 101 (691,150) → | .086906 | .093916 | +.007009 | .000501 | +.007009 |

The door probes show real slopes in the same directions as the images.
At tour 49 the texture factor alone changes from .6306 to .6774.
Tour 101 advances about 10 cm along EastPier at grazing incidence.
These linear, diffuse-only estimates cannot turn a display-code failure
into a pass. They help distinguish a physical gradient from a seam.

### Lintel to EastPier at tour 10

The two adjacent plaster samples have identical off RGB (198,201,201).
R8 isolated RGB goes from (182,139,117) to (183,139,117). The flipped
capture goes from (182,140,118) to (167,120,99). The two reference
seed deltas are +.000048 and −.000045. The 20-code green step has no
corresponding diffuse gradient in the walks.

Both rays reach z = −2.325 at y = 3.895405, separated horizontally by
8.71 mm. The Lintel edge spans y = 2.9 to 4 while EastPier spans 0 to 4.
The SDK x coordinates are 1.200000048 and 1.199999928. The two edges
overlap by one FP32 step but have different keys. The ordinary seam
builder needs an entire reversed edge match. The private builder also
excludes remeshed pairs from that averaging.

* Lintel faces 106–107 remain regular at level four. At their upper
  right corner, the two diagonal slots 3478 and 3503 share a final
  value, with separate origins inset 5.96 and 11.91 mm in x and 5.46
  and 2.73 mm down. Their incident red changes from .30093 to .29727.
* EastPier faces 94–95 use level six with a single independent upper
  left slot 3338. Its regular origin was 4.64 mm inward and 6.63 mm
  down. The local origin is only 0.030 μm inward and 0.119 μm down.
  Incident red changes from .30073 to .22547. The next point down,
  3337, changes only from .31574 to .31444.
* The origin selector uses the minimum axis gap over every footprint.
  The Step overlaps the base of EastPier by 0.119 μm in x. A quarter
  of that gap limits the offset even at the ceiling. This explains the
  small displacement. The experiment does not isolate the effect of
  displacement from all other solver changes.

The two pixels use disjoint slots (3477,3482,3478) and (3337,3344,3338).
The latter gives 84.08% weight to 3338. Reconstructing the two incident
red samples yields .30389 and .23956. A connectivity change inside one
chart cannot enforce equal lighting along that partial shared edge.

### Reproduce the connectivity audit

The [paired means and sample positions](local-edges.npz) have SHA-256
`43c697511423f5d7386e236376476710cd4ece85eecdba46d1d377ee687e9cdd`.
The replay checks the archived inputs, reconstructed positions, sample
counts, texture factors and statistics. Regeneration requires g++ and a
new output path. The seam probe regenerated the directory and all trace
UVs, matching the private SDK's sealed table and UV hashes.

```powershell
python -B tools/gi-production/verify/local_edges.py --root .cache/gi-flip-proof
python -B tools/gi-production/verify/local_edges.py --flip-weights .cache/gi-localflip.jsonl
python -B tools/gi-production/verify/comparison/unity/local_patch.py --replay docs/research/gi/p1/local-edges.npz
python -B tools/gi-production/verify/comparison/unity/local_patch.py --edges .cache/gi-edge-repeat.npz
```

## Finite footprint distances

I implemented the optional
[origin correction](../../../../tools/gi-production/verify/comparison/unity/localmesh_origins.py)
and extended the image replay. This is a check of my own correction.
The independent reference is the archived FP64 walk above. I ran the
following commands on the fourth Windows capture and strict field.

```powershell
python -B tools/gi-production/verify/local_edges.py --root .cache/gi-finite-proof
python -B tools/gi-production/verify/local_edges.py --finite-weights .cache/gi-localfinite.jsonl
python -B tools/gi-production/verify/comparison/unity/localmesh_origins.py
```

### Geometry

The correction uses the nearest positive distance to each **finite**
rectangle edge in the same maximum norm as the two-coordinate step.
It includes the distance to the tangential interval. An incident side
at distance zero is ignored while the opposite and adjacent sides
can still constrain the offset. The radius retains the quarter-gap
bound and the shortest incident edge divided by 100,000. Every rounded
FP32 origin must still be exterior and visible to every incident cell.
The distant sliver, paired 1 mm walls, independent point contacts and
rejection of an unrepresentable gap passed.

Both flipped directory hashes were unchanged. The sealed and open UV
hashes matched the private cook. Exactly 21 origins moved per state,
three on Atrium, six on Step and six on each of the two z sides of
EastPier. The original 1,596 sealed and 1,180 open positions still
require 12,768 and 9,440 bytes. Together with the 50,468 and 36,864
byte directories this gives 63,236 and 46,304 bytes per state. The
GPU atlas still replaces each 552-byte pair directory with 1,040 or
832 bytes of ordered bin bounds. The extra GPU words cost 50,956 and
37,144 bytes per atlas.

Slot 3338 now sits 6.676 μm inward and 6.676 μm below the ceiling.
Its incident red rose from .22547 to .29601. Slots 3478 and 3503
remained averaged at .29731. At tour 10 (762,0) → the two pixel
weights and slots are unchanged from the flipped trial. Reconstructed
incident red is .30394 → .29902. The two combined pixels now both
read (223,216,213). Isolated RGB is (182,140,118) → (182,139,117).
This is consistent with the smooth reference. The meshes still use
different edge knots and independent samples.

### Additional ranking across object boundaries

The `coplanar` rows inspect horizontal and vertical pairs where R8 and
off both differ by at most two codes. Each endpoint must retain its
own object, axis and side at the center and four diagonal offsets of
±1/32 pixel. The objects must differ while their finish, orientation
and authored plane coordinate agree to twelve decimal places. The
analytic plane intersection rejects impossible pairs before checking
all 23 boxes for visibility. This ranking includes black pixels and
reports the maximum gap above two per distinct pair of faces.

No combined pair exceeded two codes across these boundaries. The door
had no isolated violation. The tour isolated peaks both changed by
one code relative to the R8 difference.

| Tour pair | Plaster objects | Off RGB at both pixels | R8 isolated blue | Finite isolated blue |
|---|---|---|---:|---:|
| 10 (489,72) → | WestPier to Lintel | (192,194,192) | 138 → 140 | 137 → 140 |
| 294 (938,2) → | Lintel to EastPier | (195,198,198) | 124 → 126 | 124 → 127 |

**Both peaks fail the smooth-input check.** Fresh paired walks at those
exact centers found no resolved physical step. Each difference below is
less than two paired standard errors in magnitude, in luminance and in
the disputed blue channel. The small measured means cannot establish
zero gradient, and linear samples cannot predict the display transform
exactly. They provide no evidence for exempting either three-code pair.

| Tour pair | Linear Y left → right | ΔY ± SE | Linear blue left → right | Δblue ± SE |
|---|---|---|---|---|
| 10 (489,72) → | .163856 → .164120 | +.000264 ± .000523 | .099638 → .100128 | +.000490 ± .000295 |
| 294 (938,2) → | .136252 → .136206 | −.000047 ± .000488 | .085123 → .084818 | −.000305 ± .000394 |

The [separate archive](local-seams.npz) stores the same 32 per-endpoint
RGB means, positions and counters as the earlier walk comparison. Each
endpoint used 65,536 paths through order 16 with pair ID 100 to keep
the streams separate from the earlier tour 10 probe. Both pairs passed
the same finish, plane and normal tests. SHA-256 is
`7103f50e6acb45c3e03fde996b73058b54f94bdf2642c715a815cb4874e2bc0d`.
The original paired archive retained its digest and replayed unchanged.

```powershell
python -B tools/gi-production/verify/comparison/unity/local_patch.py --replay docs/research/gi/p1/local-seams.npz
python -B tools/gi-production/verify/comparison/unity/local_patch.py --seams .cache/gi-seam-repeat.npz
```

### Whole replay

All 1,542 images passed the original file, off, dark, positive response,
matte, metal and return controls. The same three isolated zeros persisted
at tour 24, 58 and 304. The original floor sample row stayed unchanged.
The single-object tour peaks remain at 49 and 101, and the raw maxima
span North and EastPier at different depths.

| R8 smooth in the same arm | New gaps above 2 | Above 10 | Frames above 10 | Peak | Stable single-object peak |
|---|---:|---:|---:|---:|---:|
| Door combined | 248,800 | 0 | 0 | 5 | 5 |
| Door isolated | 401,120 | 0 | 0 | 7 | 7 |
| Tour combined | 2,007,715 | 1,643 | 172 | 23 | 7 |
| Tour isolated | 3,374,171 | 3,482 | 213 | 54 | 9 |
