//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
)

// Geometry only. Count a whole disk at a real dihedral edge before
// visibility, sidedness, sector clipping or representable site tests.
// Distance to a convex support is computed in its actual world plane.
func polarScaleDistance(q, n contactPoint, p []contactPoint) float64 {
	best := math.Inf(1)
	pos, neg := false, false
	a := p[len(p)-1]
	for _, b := range p {
		e, d := b.Subtract(a), q.Subtract(a)
		if ee := e.LengthSquared(); ee > 0 {
			s := n.Dot(e.Cross(d))
			pos, neg = pos || s > 0, neg || s < 0
			best = min(best, d.Subtract(e.Scale(max(0, min(1, d.Dot(e)/ee)))).LengthSquared())
		}
		a = b
	}
	if pos != neg {
		return 0
	}
	return math.Sqrt(best)
}

type polarScaleEdge struct {
	p, axis contactPoint
	length  float64
	face    int
}

// Orient towards the receiving hemisphere. Include crossing edges, but
// distinguish them from genuine feet with an endpoint on the plane.
func (e polarScaleEdge) foot(origin, n contactPoint) (q contactPoint, endpoint, ok bool) {
	c := n.Dot(e.axis)
	if math.Abs(c) < 1-5e-13 {
		return q, false, false
	}
	d := e.p.Subtract(origin).Dot(n)
	d2 := d + c*e.length
	lo, hi := min(d, d2), max(d, d2)
	if lo > contactTolerance || hi < .25-contactTolerance {
		return q, false, false
	}
	return e.p.Subtract(e.axis.Scale(d / c)), math.Abs(lo) <= contactTolerance, true
}

func TestPolarScale(t *testing.T) {
	dir, path := os.Getenv("KAIJU_GI_CHART_INPUT"), os.Getenv("KAIJU_GI_PLACEMENTS")
	if dir == "" || path == "" || matrix.FloatBits != 32 {
		t.Skip("requires original Nocturne placements")
	}
	t.Setenv("KAIJU_GI_PANEL_CUT", "")
	t.Setenv("KAIJU_GI_SUBPANELS", "")
	c := newCompactFixture(t, dir, path)
	geo, err := contactGeometry(c.parts, c.layout)
	if err != nil {
		t.Fatal(err)
	}
	var object []int
	for j, p := range c.parts {
		for range len(p.Indices) / 3 {
			object = append(object, j)
		}
	}
	normal := func(i int) contactPoint {
		p := exteriorFace(geo[i])
		return p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
	}
	var edges []polarScaleEdge
	distribution := make([]int, len(c.parts))
	order := make([]uint32, len(geo))
	for i, f := range geo {
		order[i] = uint32(i)
		p := exteriorFace(f)
		for j, h := range f.neighbor {
			if int(h) <= i+1 {
				continue
			}
			e := p[(j+1)%3].Subtract(p[j])
			if e.Length() < .25-contactTolerance || normal(i).Cross(normal(int(h)-1)).Length() <= 1e-6 {
				continue
			}
			edges = append(edges, polarScaleEdge{p[j], e.Normal(), e.Length(), i})
			distribution[object[i]]++
		}
	}
	t.Logf("all placements=%d faces=%d manifold nonparallel edges >=.25m=%d per placement %v. Tolerances: 1um, 1urad. Proximity does not imply visibility or admissible query.", len(c.parts), len(geo), len(edges), distribution)
	tree := make([]contactNode, len(geo)*2-1)
	buildContactTree(tree, order, geo)
	a := &c.atlas
	leaves := make([][]int, len(geo))
	for k, r := range a.Rects {
		if r.W*r.H > 0 {
			id := a.Regions.Faces[k]
			leaves[id] = append(leaves[id], k)
		}
	}
	radius := .125
	if os.Getenv("KAIJU_GI_POLAR_CELL") == "1" {
		radius = .25
	}
	t.Logf("lateral radius=%.3f", radius)
	type key struct{ edge, support int }
	type count struct {
		before, across, nearby map[key]bool
		ends                   map[key]bool
		faces, touch, near     map[key]bool
	}
	var scale [2]count // endpoint only, then crossing allowed
	for i := range scale {
		scale[i] = count{
			before: map[key]bool{}, across: map[key]bool{}, nearby: map[key]bool{},
			ends: map[key]bool{}, faces: map[key]bool{}, touch: map[key]bool{}, near: map[key]bool{},
		}
	}
	for i, e := range edges {
		box := geo[e.face].bounds()
		for k := range 3 {
			box.lo[k] -= matrix.Float(radius)
			box.hi[k] += matrix.Float(radius)
		}
		for k := 0; k < len(tree); {
			v := tree[k]
			if !box.overlaps(v) {
				k += int(v.size)
				continue
			}
			k++
			id := int(v.face)
			if v.size != 1 {
				continue
			}
			p, n := exteriorFace(geo[id]), normal(id)
			q, endpoint, ok := e.foot(p[0], n)
			if !ok {
				continue
			}
			dist := polarScaleDistance(q, n, p[:])
			if dist > radius {
				continue
			}
			side := 0
			if e.axis.Dot(n) < 0 {
				side = 1
			}
			for j, s := range scale {
				if j == 0 && !endpoint {
					continue
				}
				if dist <= contactTolerance {
					s.before[key{i, id}] = true
				}
			}
			if len(leaves[id]) == 0 {
				continue
			}
			frame, err := makeCacheFrame(a.Axes[id], geo[id])
			if err != nil {
				t.Fatal(err)
			}
			for _, leaf := range leaves[id] {
				poly := frame.triangle
				if a.owner(uint32(id), a.Regions.Anchors[leaf], &poly) != uint32(leaf) || poly.n < 3 {
					t.Fatal("lost convex support", leaf)
				}
				var pts [len(poly.points)]contactPoint
				for j, xy := range poly.points[:poly.n] {
					pts[j] = frame.o.Add(frame.u.Scale(xy[0])).Add(frame.v.Scale(xy[1]))
				}
				d := polarScaleDistance(q, n, pts[:poly.n])
				if d > radius {
					continue
				}
				for j, s := range scale {
					if j == 0 && !endpoint {
						continue
					}
					s.near[key{i, leaf}] = true
					s.across[key{i, id}] = true
					s.nearby[key{i, side}] = true
					if d <= contactTolerance {
						s.touch[key{i, leaf}] = true
						s.faces[key{i, id}] = true
						s.ends[key{i, side}] = true
					}
				}
			}
		}
	}
	for i, s := range scale {
		t.Logf("allowCrossing=%v uncut faces touched=%d exposed disk faces=%d disk oriented edge IDs=%d (merging multiple parallel planes)", i != 0, len(s.before), len(s.across), len(s.nearby))
		t.Logf("allowCrossing=%v touching support unique oriented edges=%d faces×edge=%d leaf×edge=%d disk-overlapping leaf×edge=%d", i != 0, len(s.ends), len(s.faces), len(s.touch), len(s.near))
		names := [...]string{"feet", "footFaces", "footLeaves", "diskLeaves", "diskFaces", "diskOrientedEdges"}
		for j, num := range []int{len(s.ends), len(s.faces), len(s.touch), len(s.near), len(s.across), len(s.nearby)} {
			rows := int64(num) * 32 * 2
			t.Logf("case=%s rows=%d query+32hitBytes=%d at656Bytes=%d 6144Candidates=%d", names[j], rows, rows*400, rows*656, rows*6144)
		}
	}
	allSeen := map[key]bool{}
	crossSeen := map[key]bool{}
	missing := 0
	total, reached, touched, crossing, weighted, allWeight := 0, 0, 0, 0, 0, 0
	for _, v := range c.views {
		n, m, extra, w, nw := 0, 0, 0, 0, 0
		score := make([]byte, len(v.probes))
		seen := map[key]bool{}
		probe := func(index int, q chartref.Query, weight int) {
			id := c.toPlayer[q.Face]
			p, normal := exteriorFace(geo[id]), normal(id)
			leaf := int(a.owner(uint32(id), q.Position, nil))
			supported := leaf < len(a.Rects) && a.Rects[leaf].W != 0
			if !supported {
				t.Logf("missing support tick=%d probe=%d face=%d", v.tick, index, q.Face)
				missing++
			}
			closest, strict := math.Inf(1), math.Inf(1)
			yes := false
			for j, e := range edges {
				foot, end, ok := e.foot(p[0], normal)
				if !ok {
					continue
				}
				d := foot.Subtract(cacheWorld(q.Position))
				r := d.Subtract(normal.Scale(d.Dot(normal))).Length()
				closest = min(closest, r)
				if index >= 0 && r <= radius && supported {
					k := key{j, leaf}
					if !scale[1].near[k] {
						t.Fatal("crossing disk not counted", v.tick, index, k)
					}
					crossSeen[k] = true
				}
				if !end {
					continue
				}
				strict = min(strict, r)
				if r <= radius && supported {
					k := key{j, leaf}
					if !scale[0].near[k] {
						t.Fatal("disk not counted", v.tick, index, k)
					}
					yes = yes || scale[0].touch[k]
					if index >= 0 {
						seen[k], allSeen[k] = true, true
					}
				}
			}
			if v.tick == 181 || closest <= radius {
				t.Logf("tick=%d probe=%d face=%d leaf=%d q=%v nearestEndpoint=%.8g nearestAllowCrossing=%.8g touching=%t", v.tick, index, q.Face, leaf, q.Position, strict, closest, yes)
			}
			if index < 0 {
				return
			}
			score[index] = '.'
			if closest <= radius {
				score[index] = 'X'
			}
			if strict <= radius {
				score[index] = 'E'
				n++
				nw += weight
			}
			if yes {
				m++
			}
			if closest <= radius {
				extra++
			}
			w += weight
		}
		for j, q := range v.probes {
			probe(j, q, v.weights[j])
		}
		if v.tick == 181 {
			probe(-1, c.openingProbe(t, dir), 0)
		}
		total += len(v.probes)
		reached += n
		touched += m
		crossing += extra
		allWeight += w
		weighted += nw
		t.Logf("tick=%d probes=%d endpoint=%d touching=%d allowCrossing=%d sampleWeight=%d/%d uniqueLeafSupports=%d E=endpoint X=crossOnly %s", v.tick, len(v.probes), n, m, extra, nw, w, len(seen), score)
	}
	t.Logf("missing legacy support=%d, included in distance check", missing)
	t.Logf("all public crossing-allowed uniqueLeafSupports=%d rows=%d", len(crossSeen), len(crossSeen)*64)
	t.Logf("all public probes=%d endpoint=%d touching=%d allowCrossing=%d sampleWeight=%d/%d uniqueLeafSupports=%d rows=%d. Slit=-1 extra, excluded from sums. Weights are sparse estimates, not actual pixel coverage.", total, reached, touched, crossing, weighted, allWeight, len(allSeen), len(allSeen)*64)
}
