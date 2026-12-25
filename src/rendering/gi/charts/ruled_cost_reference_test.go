//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"encoding/binary"
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Count the packed reader, not Go slice capacities. Retain the existing
// 12-word original face frames and five-word half-plane nodes. A surviving
// leaf key addresses a variable-size descriptor in words, replacing the
// old rectangle index. The existing mesh prefix is charged separately.
type ruledCost struct {
	nodes, constants, lines, grids, stations, tableStations int
	texels, distinct, previous, longest, tallest            int
	aliased, fallback, missing, queries                     int
	sharedStations                                          map[string]int
	rects                                                   []PieceRect
}

func (c *ruledCost) add(t *testing.T, g ruledGrid, previous int) {
	w, h := g.width, g.height
	if w < 1 || h < 1 || w > 1024 || h > 512 || len(g.stations) >= 1024 {
		t.Fatal("unpackable ruled patch", w, h, len(g.stations))
	}
	c.rects = append(c.rects, PieceRect{W: w, H: h})
	c.previous += previous
	c.texels += w * h
	c.stations += len(g.stations)
	c.longest, c.tallest = max(c.longest, w), max(c.tallest, h)
	switch {
	case w == 1 && h == 1:
		c.constants++
		c.distinct++
		return
	case h == 1:
		c.lines++
	default:
		c.grids++
		c.tableStations += len(g.stations)
		// Distinct patches cannot share light solely because they have
		// the same shape. Only count exact reuse of the FP32 reader data.
		if c.sharedStations == nil {
			c.sharedStations = make(map[string]int)
		}
		key := make([]byte, 0, 12*len(g.stations))
		for i, s := range g.stations {
			if i > 0 && float32(s.x) <= float32(g.stations[i-1].x) {
				c.aliased++
			}
			for _, x := range [...]float64{s.x, s.lo, s.hi} {
				key = binary.LittleEndian.AppendUint32(key, math.Float32bits(float32(x)))
			}
		}
		c.sharedStations[string(key)] = len(g.stations)
	}
	// A collapsed cross section can map multiple texels to exactly one
	// physical point. Count these once only in the sharing challenge,
	// always within the same leaf. This does not save texture addresses.
	points := make(map[cacheUV]bool, w*h)
	for y := range h {
		for x := range w {
			points[g.sample(x, y)] = true
		}
	}
	c.distinct += len(points)
}

func (c *ruledCost) report(t *testing.T, label string, faces, prefix int) {
	patches := c.constants + c.lines + c.grids
	if patches != len(c.rects) || c.distinct > c.texels {
		t.Fatal("inconsistent ruled census")
	}
	// Atlas XY, dimensions and station count in two words. Nonconstants
	// also store FP32 origin and axis and one length or station offset.
	// Lines need no station table. A grid has three FP32s per station.
	tree := 48*faces + 20*c.nodes
	headers := 8*patches + 20*(c.lines+c.grids)
	meta := tree + headers + 12*c.tableStations
	t.Logf("%s nodes=%d patches=%d constants/lines/grids=%d/%d/%d stations=all:%d stored:%d maxWH=%dx%d oldRows=%d ruledTexels=%d distinctUV=%d",
		label, c.nodes, patches, c.constants, c.lines, c.grids, c.stations, c.tableStations, c.longest, c.tallest, c.previous, c.texels, c.distinct)
	t.Logf("%s bytes frames+nodes=%d patchHeaders=%d stations=%d geometry=%d withMeshPrefix=%d tightRGBA16F=%d queries+taps=%d",
		label, tree, headers, 12*c.tableStations, meta, meta+prefix, 8*c.texels, 16*c.texels)
	t.Logf("%s non-increasing FP32 station pairs=%d original-anchor fallback=%d unresolved=%d distinctQueries=%d", label, c.aliased, c.fallback, c.missing, c.queries)
	if c.missing != 0 || c.queries <= 0 || c.queries > c.distinct {
		t.Errorf("%s invalid receiver ownership or count", label)
	}
	a := PieceAtlas{Rects: c.rects}
	if err := a.pack(); err != nil {
		t.Logf("%s does not fit original atlas shelves: %v", label, err)
	} else {
		t.Logf("%s original shelves=%dx%d oneRGBA16F=%d paddedTexels=%d", label, a.Width, a.Height, 8*a.Width*a.Height, a.Width*a.Height-c.texels)
	}
	// Alternate packing only. A tagged leaf can directly encode a constant
	// texel index. A line uses two address words and a 3-float affine
	// projection. Keep the tree, original identity and private grid samples.
	unique := 0
	for _, n := range c.sharedStations {
		unique += n
	}
	compact := tree + prefix + 20*c.lines + 28*c.grids + 12*unique
	t.Logf("%s exact reusable stations=%d compactBytesWithPrefix=%d mobile6MBMargin=%+d association ceiling 4B records/row mobile5MB=%.2f desktop28MB=%.2f",
		label, c.tableStations-unique, compact, 6000000-compact, 5e6/(4*float64(c.queries)), 28e6/(4*float64(c.queries)))
}

// TestRuledCost traverses the real packed cuts independently of probe
// selection. The conditional column assumes external eyes, near planes
// and sources as in TestExposedPieceCost. Never prune a partial overlap,
// bypass a unary rejection branch, or remove any original blocker.
func TestRuledCost(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			a, err := BuildPieceAtlas(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			faces, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			volumes, owner := exposedVolumes(t, parts, faces)
			// As in cacheTopology, only repeated provoking corners acquire
			// a second ID. Draw headers, alignment and mesh buffers excluded.
			prefix := 0
			for _, part := range parts {
				prefix += 4 * (1 + len(part.Positions))
				seen := make([]bool, len(part.Positions))
				for i := 0; i < len(part.Indices); i += 3 {
					id := part.Indices[i]
					if seen[id] {
						prefix += 4
					}
					seen[id] = true
				}
			}
			r := &a.Regions
			old := make([]int, len(r.Faces))
			for _, q := range a.Queries {
				f := faces[q.Face].p
				p := f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V))
				key := a.owner(q.Face, p, nil)
				if key >= uint32(len(old)) {
					t.Fatal("invalid original tap", q)
				}
				old[key]++
			}
			var all, keep ruledCost
			var candidates []exteriorSolid
			var unknown, removed int
			for i, f := range faces {
				frame, err := makeCacheFrame(a.Axes[i], f)
				if err != nil {
					t.Fatal(err)
				}
				candidates = candidates[:0]
				box := f.bounds()
				for _, v := range volumes {
					if owner[i] != v.owner && box.overlaps(v.bounds) {
						candidates = append(candidates, v)
					}
				}
				n := f.p[1].Subtract(f.p[0]).Cross(f.p[2].Subtract(f.p[0])).Normal()
				extent := matrix.Vec3Max(f.p[0].Abs(), f.p[1].Abs(), f.p[2].Abs())
				adaptive := cacheWorld(n.Scale(max(1e-6, 16*matrix.FloatEpsilon*n.Abs().Dot(extent))))
				pad := contactTolerance + 8*float64(matrix.FloatEpsilon)*max(1., frame.scale)
				var walk func(uint32, cachePoly) bool
				walk = func(key uint32, p cachePoly) bool {
					if key == cacheUnknown {
						unknown++
						return false
					}
					if key&cacheBranch != 0 {
						node := r.Nodes[key&^cacheBranch:]
						line := cacheLine{math.Float32frombits(node[0]), math.Float32frombits(node[1]), math.Float32frombits(node[2])}
						left := walk(node[3], p.clip(line, true))
						right := walk(node[4], p.clip(line, false))
						all.nodes++
						if left || right {
							keep.nodes++
						}
						return left || right
					}
					if p.n < 3 || r.Faces[key] != uint32(i) {
						t.Fatal("invalid polygon", i, key, p.n)
					}
					g, err := newRuledGrid(p)
					if err != nil {
						t.Fatal("grid", i, key, err)
					}
					all.add(t, g, old[key])
					// Test the FP32 point and barycentric round trip of all
					// samples, including tips, before accepting a fallback.
					var fallback, missing int
					queries := make(map[incident.SurfaceQuery]bool)
					for y := range g.height {
						for x := range g.width {
							uv := g.sample(x, y)
							world := frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
							q, ok := a.query(int(key), f, matrix.NewVec3(world[0], world[1], world[2]))
							if !ok {
								fallback++
								if q, ok = a.query(int(key), f, r.Anchors[key]); !ok {
									missing++
									continue
								}
							}
							queries[q] = true
						}
					}
					all.fallback += fallback
					all.missing += missing
					all.queries += len(queries)
					var points [len(p.points)]contactPoint
					for j, uv := range p.points[:p.n] {
						points[j] = frame.o.Add(frame.u.Scale(uv[0])).Add(frame.v.Scale(uv[1]))
					}
					if exposedBuried(candidates, points[:p.n], cacheLift(f), adaptive, pad) {
						removed++
						return false
					}
					keep.add(t, g, old[key])
					keep.fallback += fallback
					keep.missing += missing
					keep.queries += len(queries)
					return true
				}
				walk(r.Roots[i], frame.triangle)
			}
			if len(all.rects) != len(r.Faces) || len(keep.rects)+removed != len(r.Faces) || all.nodes*5 != len(r.Nodes) || all.previous != len(a.Queries) {
				t.Fatal("tree counts changed", len(all.rects), len(keep.rects), removed, all.nodes, all.previous)
			}
			t.Logf("original faces=%d meshPrefix=%dB unknown=%d buried=%d priorAtlas=%dx%d", len(faces), prefix, unknown, removed, a.Width, a.Height)
			all.report(t, "all", len(faces), prefix)
			keep.report(t, "conditional", len(faces), prefix)
		})
	}
}
