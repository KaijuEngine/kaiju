//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"cmp"
	"math"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

// Three oriented sides through the lamp, and a base at the triangle.
// In front of the base this bounds every lamp-to-donor segment. Behind
// the base this is the triangle's shadow. Neither winding is culled.
type lampPlane struct {
	n contactPoint
	d float64
}

type lampCone [4]lampPlane

func makeLampCone(p [3]contactPoint, lamp contactPoint, shadow bool, pad float64) lampCone {
	var c lampCone
	for i, a := range p {
		n := a.Subtract(lamp).Cross(p[(i+1)%3].Subtract(lamp))
		if n.Dot(p[(i+2)%3].Subtract(lamp)) < 0 {
			n = n.Negative()
		}
		n = n.Normal()
		c[i] = lampPlane{n, n.Dot(lamp)}
	}
	n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
	dist := n.Dot(lamp.Subtract(p[0]))
	if !(math.Abs(dist) > pad) {
		return lampCone{} // coplanar or uncertain, retain and check directly
	}
	if (dist > 0) == shadow {
		n = n.Negative()
	}
	c[3] = lampPlane{n, n.Dot(p[0])}
	return c
}

// -1 outside, +1 strictly inside, 0 mixed or uncertain. Apply the same
// conservative margins to broad-phase boxes and finite clipping.
func (c *lampCone) box(b contactNode, pad float64) int {
	status := 1
	for _, p := range c {
		lo, hi := -p.d, -p.d
		for k, x := range p.n {
			a, z := x*float64(b.lo[k]), x*float64(b.hi[k])
			lo += min(a, z)
			hi += max(a, z)
		}
		if hi < -pad {
			return -1
		}
		if lo <= pad {
			status = 0
		}
	}
	return status
}

func (c *lampCone) overlaps(tri [3]contactPoint, pad float64) bool {
	var a, b [8]contactPoint
	copy(a[:], tri[:])
	n := 3
	for _, plane := range c {
		last := a[n-1]
		d := plane.n.Dot(last) - plane.d + pad
		m := 0
		for _, p := range a[:n] {
			e := plane.n.Dot(p) - plane.d + pad
			if (d < 0) != (e < 0) {
				b[m] = last.Add(p.Subtract(last).Scale(d / (d - e)))
				m++
			}
			if e >= 0 {
				b[m] = p
				m++
			}
			last, d = p, e
		}
		if m == 0 {
			return false
		}
		a, b, n = b, a, m
	}
	return true
}

type lampPair struct {
	face int
	cone lampCone
}

type lampDonorCost struct {
	rows, visits, broad, pairs, peak, empty int
}

func (c *lampDonorCost) add(visits, broad, pairs int) {
	c.rows++
	c.visits += visits
	c.broad += broad
	c.pairs += pairs
	c.peak = max(c.peak, pairs)
	if pairs == 0 {
		c.empty++
	}
}

type lampPacketCost struct {
	packets, tests, lit, dark, mixed, checks, occluded, errors int
}

// The grouping is free here. A production implementation must retain or
// reconstruct a donor ordering. No packet inherits an individual sample's
// visibility. Reject the entire box against each shadow or prove the
// entire box strictly inside one shadow. Check mixed candidates per path.
func (c *lampPacketCost) classify(w *areaWorld, lamp matrix.Vec3, paths []lampSegment, list []lampPair, pad float64) {
	box := contactNode{lo: paths[0].o, hi: paths[0].o}
	for _, p := range paths[1:] {
		box.lo, box.hi = matrix.Vec3Min(box.lo, p.o), matrix.Vec3Max(box.hi, p.o)
	}
	if len(paths) > 32 {
		d := box.hi.Subtract(box.lo)
		axis := slices.Index(d[:], slices.Max(d[:]))
		slices.SortFunc(paths, func(a, b lampSegment) int { return cmp.Compare(a.o[axis], b.o[axis]) })
		mid := (len(paths) + 31) / 64 * 32
		c.classify(w, lamp, paths[:mid], list, pad)
		c.classify(w, lamp, paths[mid:], list, pad)
		return
	}
	c.packets++
	blocked := false
	var mixed []int
	for i := range list {
		c.tests++
		state := list[i].cone.box(box, pad)
		if state > 0 {
			blocked = true
			break
		}
		if state == 0 {
			mixed = append(mixed, list[i].face)
		}
	}
	switch {
	case blocked:
		c.dark += len(paths)
	case len(mixed) == 0:
		c.lit += len(paths)
	default:
		c.mixed += len(paths)
	}
	for _, p := range paths {
		ray := tinybvh.Ray{Origin: p.o, Direction: lamp.Subtract(p.o), Limit: 1}
		got := blocked || shadowDistance(ray, &w.faces[p.id]) < 1
		if !got {
			for _, id := range mixed {
				c.checks++
				if shadowDistance(ray, &w.faces[id]) < 1 {
					got = true
					break
				}
			}
		}
		want := w.tree.IsOccluded(ray)
		if want {
			c.occluded++
		}
		if want != got {
			c.errors++
		}
	}
}

// A storage and work count for this particular conservative projection.
// Optimistically reuse a scene tree, perfect packet membership and one
// compact list per donor. No rebuild time, allocations, synchronization,
// path permutation, or timing inference. The finite padding is tested on
// the actual saved points and is not a proof for arbitrary FP32 geometry.
func TestLampCones(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 chartcheck inputs")
	}
	for _, name := range []string{"gallery", "textured", "nocturne"} {
		t.Run(name, func(t *testing.T) {
			parts := visibleParts(t, dir, name)
			faces, donors := visibleDonors(t, dir, name, parts)
			w := newAreaWorld(t, faces, donors)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			r := newVisibleRaster(t, parts, l)
			s := newVisibleSupport(t, parts, l)
			s.detail = newVisibleDetail(t, parts, l)
			r.project(t, visibleTourView(name, 12))
			pairs, weights, _ := r.samples(t, s)
			q := make([]chartref.Query, len(weights))
			for i := range q {
				q[i] = pairs[2*i]
			}
			light, _ := visibleLamp(name, 12)
			lamp := light.Position
			paths, front, seen := lampSegments(t, w, q, lamp)
			rows := make([][]lampSegment, len(faces))
			for _, p := range paths {
				rows[p.id] = append(rows[p.id], p)
			}
			geo, err := contactGeometry(parts, l)
			if err != nil {
				t.Fatal(err)
			}
			order := make([]uint32, len(faces))
			for i := range order {
				order[i] = uint32(i)
			}
			tree := make([]contactNode, 2*len(order)-1)
			buildContactTree(tree, order, geo)
			var world, active lampDonorCost
			var packets lampPacketCost
			var list []lampPair
			for i, f := range geo {
				// Include every potentially facing face in the world
				// inventory, even when the reservoir never selected it.
				lift := visibleWorld(w.lifts[i])
				p := exteriorFace(f)
				scale, facing := 1., false
				for j := range p {
					facing = facing || w.normals[i].Dot(lamp.Subtract(f.p[j])) >= 0
					p[j] = p[j].Add(lift)
					for k, x := range p[j] {
						scale = max(scale, math.Abs(x), math.Abs(float64(lamp[k])))
					}
				}
				if !facing && len(rows[i]) == 0 {
					continue
				}
				pad := 8 * float64(matrix.FloatEpsilon) * scale
				cone := makeLampCone(p, visibleWorld(lamp), false, pad)
				list = list[:0]
				visits, broad := 0, 0
				for at := 0; at < len(tree); {
					b := tree[at]
					visits++
					if cone.box(b, pad) < 0 {
						at += int(b.size)
						continue
					}
					at++
					if b.size != 1 || int(b.face) == i {
						continue
					}
					broad++
					blocker := exteriorFace(geo[b.face])
					if cone.overlaps(blocker, pad) {
						list = append(list, lampPair{int(b.face), makeLampCone(blocker, visibleWorld(lamp), true, pad)})
					}
				}
				world.add(visits, broad, len(list))
				if len(rows[i]) != 0 {
					active.add(visits, broad, len(list))
					packets.classify(w, lamp, rows[i], list, pad)
				}
			}
			for i, c := range []lampDonorCost{active, world} {
				offsets := 4 * (len(geo) + 1)
				t.Logf("%s donor faces %d x %d original faces, tree visits %d leaf candidates %d clipped pairs %d max %d empty %d. Offsets + uint16 IDs %d B, offsets + four FP32 barycentric inequalities per pair %d B",
					[]string{"sampled", "facing world"}[i], c.rows, len(geo), c.visits, c.broad, c.pairs, c.peak, c.empty, offsets+2*c.pairs, offsets+48*c.pairs)
			}
			k := 1e6 * float64(seen) / float64(front) / float64(len(paths))
			t.Logf("%d paths %d exact blocked. Packets %d tests %d, clear %d dark %d mixed %d, extra segment-triangle tests %d, errors %d. Per M front hits at this mix: %.0f packet tests, %.0f mixed paths, %.0f extra triangle tests",
				len(paths), packets.occluded, packets.packets, packets.tests, packets.lit, packets.dark, packets.mixed, packets.checks, packets.errors, k*float64(packets.tests), k*float64(packets.mixed), k*float64(packets.checks))
			if packets.errors != 0 || packets.lit+packets.dark+packets.mixed != len(paths) {
				t.Fatal("visibility mismatch")
			}
		})
	}
}
