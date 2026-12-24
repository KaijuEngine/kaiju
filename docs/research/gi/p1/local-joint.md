# Conforming boundary knots in the Gallery

The first remesh changed light far from its target. Reject that layout.
The display-only correction passed the CPU checks. The
[independent review](local-joint-check.md) covers geometry and the
[moving review](local-edges.md) records the earlier image failures.
CPU agreement alone cannot establish the two-code motion limit, measured
cost, or eligibility on the Surface Duo 2.

## Eligible edges

Start with distinct boxes of the same finish, coplanar outward faces,
an exact authored coincidence and a positive shared length. Intersect
the exposed boundary intervals after subtracting blockers on both sides.
An exact 1 mm obstruction test splits the run. Check the authored spans
against the rebased SDK bounds, rejecting gaps, changed planes and
overlap greater than a scene-scale FP32 epsilon. EastPier and Lintel
overlap by 0.119 µm after rounding. Each retains its own edge coordinate.
Joining the two ordered sets of breakpoints gives a common piecewise
linear trace along each eligible interval.

* Both poses admit the four pier-to-Lintel plaster edges, face pairs
  80/104, 82/106, 104/92 and 106/94. Each has six knots over 1.1 m.
* The open pose adds EastPier and Soffit, 86/26 with five knots over
  0.35 m. All 4.75 m of surveyed exposure pass in that pose.
* The sealed pose excludes four 0.2 m Partition and vault runs,
  136/172, 138/174, 136/184 and 138/186. At z = ±3 m a continuing
  Partition cell cannot see the other origin past the floor or ceiling.
  Holding those endpoints as unpaired hard splits clears the other
  16 knots, but dropping their constraints exposes the next four knots
  to the same obstruction. Neither test certifies the whole intervals.
  Keep the original fallback across all four. That admits 4.4 of 5.2 m.

## First trial

[Joint geometry](../../../../tools/gi-production/verify/comparison/unity/local_joint.py)
reconstructed the affected charts with shared constraints, retained
independent origins and joined their values after solving. Original
slots were reserved before assigning any new sites. Every contributing
origin had to see the opposite origin and both incident cell fans.
Tests swept from each origin to every triangle edge against projected
solids extending beyond the chart. Equality held at all 24/29 knots
and at seven interior samples per segment. The sealed/open layouts
used 6,126/6,124 active sites, 1,029,168/1,028,832 rays and 59,288/46,414
bytes each including origin and publication data. The maximum bin had
18/19 candidates.

The [first CPU solve](resume-joint.zip) changed 2,372/4,532 of 6,228
slots at ticks 10/1041 compared with [finite](resume-finite.zip).
Even the first 500 slots changed in 210/260 places, peaking at
0.001288/0.001896 in an RGB channel. Resampling the interior and
changing the donor representation affected later orders of transport.
Sparse energy and local seam agreement both missed that failure.

## Display-only correction

[Display geometry](../../../../tools/gi-production/verify/comparison/unity/local_display.py)
retains the finite solver, including its FP32 sites, origin stream,
triangle connectivity and ordinary diagonal averages. For the display
table, recover original uncut triangles by their lattice IDs. Subdivide
only boundary cells containing a missing knot. Preserve old interiors
and all unrelated chart bytes. Cut charts 92 and 94 keep their original
transport triangles too.

Each pair uses **one shared dormant display slot**. Read both original
boundary traces from the finite publication, linearly interpolate when
the knot falls between two originals, then average the two sides. Both
chart vertices address this same output. None of the values feed back
into the solver. The recipe stores five uint16 indices and two FP32
weights. Repeated source IDs with zero weight encode exact old vertices.
Certify visibility between all distinct contributors, including both
origins of regular diagonal averages, and from each contributor to both
complete display fans. Reject a missing or ambiguous source. Every child
cell lies inside its original triangle and child areas sum exactly to
the parent area.

| Geometry check | Sealed | Open |
|---|---:|---:|
| Charts with display changes | 6 | 8 |
| Original cells within them, unchanged / affected | 311 / 45 | 364 / 56 |
| Added cells | 20 | 24 |
| Equal packed traces at knots and interval probes | 164 | 197 |
| Lookup probes / triangle tests | 23,733 / 96,353 | 18,305 / 75,520 |
| Shared edges / exterior constraints | 3,692 / 767 | 2,823 / 663 |
| Successful affine ramp checks | 7,380 | 5,642 |
| Maximum bin | 18 | 19 |
| Active sites / rays | 6,130 / 1,029,840 | 6,134 / 1,030,512 |
| Display destinations / dormant sites | 24 / 98 | 29 / 94 |

The [SDK cook](../../../../tools/gi-production/local_incident.py) stores
the transport table and a lossless delta. It reconstructs the display
table into the normal upload buffer. The second full table exists
temporarily on the host and must also be charged at peak.

| Bytes per state | Sealed | Open |
|---|---:|---:|
| Transport table | 50,468 | 36,864 |
| Lossless FP32 origin deltas | 3,556 | 2,604 |
| Geometry key | 32 | 32 |
| Display patch | 4,868 | 6,266 |
| Publication recipes | 432 | 522 |
| SDK string reference | 16 | 16 |
| **Retained total** | **59,372** | **46,304** |
| Separate transient display table | 55,132 | 42,984 |

Both retained states fit the per-state 64 KiB limit. The diagnostic Go
overlay uses a 24-byte slice in place of the SDK string. These figures
exclude other field storage, GPU allocations and concurrent generations.
They do not establish the mobile peak.

## Reproduction

Run from the repository root with the same Python dependencies as the
[local mesh](localmesh.md) checks.

```powershell
python -B tools/gi-production/verify/comparison/unity/local_joint.py
python -B tools/gi-production/verify/comparison/unity/local_display.py --finite docs/research/gi/p1/resume-finite.zip --published docs/research/gi/p1/resume-display.zip
```

The [actual publication](resume-display.zip) matched independent FP32
reconstruction bit for bit for all 118,332 RGB triples across 19 keys.
All 24 destinations differed on each of 15 powered sealed keys and all
29 on open key 1041. No slot differed at blackout 325, 328 or 360.
Every destination previously held zero. All regular diagonal aliases
used by the changed charts agreed in the control. The published JSONL
SHA-256 prefixes are `773bf9060045` for finite, `894eeb00448e` for the
first joint solve and `863c3cfac066` for display. Display directories
start with `7c1ccbd9bab5` sealed and `7666fe0371bc` open.

Regular display vertices use rounded SDK coordinates. Up to
0.954 µm separates an old nominal vertex from the packed reconstruction.
Unchanged connectivity and transport values cannot guarantee identical
shader rounding or occlusion at raster samples. Check the complete
calibrated, direct, blackout and moving sequences in the playable build.
