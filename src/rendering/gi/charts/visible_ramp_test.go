// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"math"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/tinybvh"
)

type visibleBlend struct {
	a, b int
	u    float32
}

func (b visibleBlend) value(q []chartref.Estimate) float64 {
	return (1-float64(b.u))*float64(q[b.a].RGB[0]) + float64(b.u)*float64(q[b.b].RGB[0])
}

type visibleRamp struct {
	blend                                                              [256]visibleBlend
	sites, groups, interpolated, fallback, checks, guards, audit, kept int
}

// Keep all original physical groups. For a group extending over 8 cm
// from its anchor, use covered extrema on the widest world-space axis.
// Store the two actual samples only if used. A failed assignment keeps
// the original covered anchor. Every contributing path is audited.
func (r *visibleRamp) fit(t *testing.T, s *visibleSupport, face uint32, p []matrix.Vec3, owner []int, local []patchPoint, cuts []spanLine) {
	if s.detail == nil || s.refine != nil {
		t.Fatal("invalid ramp mode")
	}
	var head, next [256]uint16
	for i := len(owner) - 1; i >= 0; i-- {
		root := owner[i]
		next[i], head[root] = head[root], uint16(i+1)
		r.blend[i] = visibleBlend{root, root, 0}
	}
	canUse := func(a, i int) bool {
		if a == i {
			return true
		}
		r.checks++
		if s.detail.reject(t, p[a], p[i]) {
			return false
		}
		for _, cut := range cuts {
			r.guards++
			if r.guards > 1<<27 {
				t.Fatal("ramp finite contact work cap")
			}
			if cross, near := spanBarrier(local[a], local[i], cut); cross || near {
				return false
			}
		}
		return true
	}
	for root, h := range head[:len(owner)] {
		if h == 0 {
			continue
		}
		first := int(h - 1)
		lo := [3]int{first, first, first}
		hi := lo
		radius := matrix.Float(0)
		for j := h; j != 0; j = next[j-1] {
			i := int(j - 1)
			radius = max(radius, p[i].Subtract(p[root]).LengthSquared())
			for k := range 3 {
				if p[i][k] < p[lo[k]][k] {
					lo[k] = i
				}
				if p[i][k] > p[hi[k]][k] {
					hi[k] = i
				}
			}
		}
		if radius <= .08*.08 {
			continue
		}
		axis := 0
		width := func(k int) matrix.Float { return p[hi[k]][k] - p[lo[k]][k] }
		for k := 1; k < 3; k++ {
			if width(k) > width(axis) {
				axis = k
			}
		}
		a, b := lo[axis], hi[axis]
		r.groups++
		for j := h; j != 0; j = next[j-1] {
			i := int(j - 1)
			u := float32((p[i][axis] - p[a][axis]) / width(axis))
			if !(u >= 0 && u <= 1) {
				t.Fatal("nonconvex ramp")
			}
			if u < 1 && !canUse(a, i) || u > 0 && !canUse(b, i) {
				r.fallback++
				continue
			}
			switch u {
			case 0:
				r.blend[i] = visibleBlend{a, a, 0}
			case 1:
				r.blend[i] = visibleBlend{b, b, 0}
			default:
				r.blend[i] = visibleBlend{a, b, u}
				r.interpolated++
			}
		}
	}
	var used [256]bool
	for i, b := range r.blend[:len(owner)] {
		for k, id := range [2]int{b.a, b.b} {
			if k == 1 && b.a == b.b {
				continue
			}
			if owner[id] != owner[i] {
				t.Fatal("crossed group")
			}
			if !used[id] {
				used[id] = true
				r.sites++
				if id == owner[id] {
					r.kept++
				}
			}
			// The original group audit covers original-anchor segments.
			if id != i && id != owner[i] {
				r.audit++
				o := p[id].Add(s.normals[face].Scale(1e-5))
				if s.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: p[i].Subtract(p[id]), Limit: 1}) {
					t.Fatal("blocked endpoint")
				}
			}
		}
	}
	if r.sites > visibleSiteLimit {
		t.Fatal("ramp site limit", r.sites)
	}
}

func TestVisibleRampIsolation(t *testing.T) { checkVisibleThinAndConcave(t, true, false, true) }
func TestVisibleRampCapacity(t *testing.T)  { checkVisibleDetail(t, true) }

func TestVisibleRampProof(t *testing.T) {
	if os.Getenv("KAIJU_GI_VISIBLE_REF") != "1" {
		t.Skip("set KAIJU_GI_VISIBLE_REF=1")
	}
	for _, sealed := range []bool{true, false} {
		var e, b, truth [pairedSeeds + 1]float64
		var n, positives, base int
		var ramp visibleRamp
		for _, phase := range []matrix.Float{1, 2, 4, 6, 7} {
			parts, faces, q := worldEmitter(phase/32, sealed)
			l, err := BuildCompact(parts, 512, 256, 4)
			if err != nil {
				t.Fatal(err)
			}
			s := newVisibleSupport(t, parts, l)
			s.detail = newVisibleDetail(t, parts, l)
			s.ramp = &ramp
			blend := make([]visibleBlend, len(q))
			for face := range 2 {
				var points []matrix.Vec3
				var ids []int
				for i, h := range q {
					if h.Face == face {
						ids = append(ids, i)
						points = append(points, h.Position)
					}
				}
				s.group(t, uint32(face), points, make([]int, len(ids)))
				for i, j := range ids {
					v := ramp.blend[i]
					blend[j] = visibleBlend{ids[v.a], ids[v.b], v.u}
				}
			}
			if s.assigned != len(q) || s.validationBlocked != 0 || s.validationRays+s.sites != len(q) {
				t.Fatal("incomplete or blocked support")
			}
			base += s.sites
			black, err := chartref.EvaluateEmissive(faces, nil, nil, func(int, matrix.Float, matrix.Float) matrix.Vec3 { return matrix.Vec3{} }, q, 16384, 71)
			if err != nil {
				t.Fatal(err)
			}
			for rep := range len(e) {
				count, seed := 65536, uint64(0xd4050+rep-1)
				if rep == 0 {
					count, seed = 16384, 71
				}
				values, err := chartref.EvaluateEmissive(faces, nil, nil, worldEmission, q, count, seed)
				if err != nil {
					t.Fatal(err)
				}
				for i, v := range blend {
					want, got := float64(values[i].RGB[0]), v.value(values)
					if v.value(black) != 0 || black[i] != (chartref.Estimate{}) {
						t.Fatal("nonzero blackout")
					}
					if (want > 0) != (!sealed || q[i].Position[0] < phase/32) || (got > 0) != (want > 0) {
						t.Fatal("incorrect emitter support")
					}
					if rep == 0 {
						n++
						if got > 0 {
							positives++
						}
					}
					e[rep] += math.Abs(got - want)
					b[rep] += got
					truth[rep] += want
				}
			}
		}
		if n != 120 || sealed && positives != 60 || !sealed && positives != 120 {
			t.Fatal("missing support")
		}
		for i, x := range truth {
			e[i] *= 100 / x
			b[i] *= 100 / x
		}
		mean, de := pairedInterval([pairedSeeds]float64(e[1:]))
		light, db := pairedInterval([pairedSeeds]float64(b[1:]))
		t.Logf("sealed %v: %d/%d positive, sites %d -> %d, ramps %d retained original %d blended %d fallback %d checks %d audit %d. Original seed %.3f%% absolute %.3f%% energy. Six seeds %.3f +/- %.3f%% error %.3f +/- %.3f%% brightness. Confirmed rejection %v", sealed, positives, n, base, ramp.sites, ramp.groups, ramp.kept, ramp.interpolated, ramp.fallback, ramp.checks, ramp.audit, e[0], b[0], mean, de, light, db, mean-de > 15 || light+db < 95 || light-db > 105)
	}
}
