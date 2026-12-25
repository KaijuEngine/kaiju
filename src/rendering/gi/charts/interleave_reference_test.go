//go:build gireference && surfacegi && !android

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"math"
	"math/bits"
	"os"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// Independent pixel replay. Use the published ray sequence, the scalar
// area-density calculation and FP64 reference intersection on both segments.
func interleaveSample(x, y int, sphere bool) (matrix.Float, matrix.Float) {
	i := uint32(x&7) + 8*uint32(y&7)
	rank, shift, salt := (27*i+39)%64, uint32(21), uint32(0x94d049bb)
	if sphere {
		rank, shift, salt = (45*i+17)%64, 43, 0x7f4a7c15
	}
	rank ^= rank >> 3
	h := uint32(x)*0x9e3779b9 ^ uint32(y)*0x85ebca6b ^ salt
	h = (h ^ (h >> 16)) * 0x7feb352d
	h = (h ^ (h >> 15)) * 0x846ca68b
	h ^= h >> 16
	index := func(i, j uint32) matrix.Float { return (matrix.Float(i*65536+j) + .5) / (64 * 65536) }
	return index(rank, h&65535), index(bits.Reverse32(rank)>>26^shift, h>>16) * (2 * math.Pi)
}

type interleaveReplay struct {
	*freshPool
	raster *visibleRaster
	guards *guardProbe
	hidden *reflectorWorld
}

// Keep the ordinary and black-material outputs separate until after both
// half publications. Masking non-red hits before rounding is not equivalent.
func (s *interleaveReplay) pixel(t *testing.T, q chartref.Query, x, y int) (out [2]matrix.Vec3) {
	p, n := q.Position.Add(s.lifts[q.Face]), s.normals[q.Face]
	axis := matrix.Vec3{1, 0, 0}
	if matrix.Abs(n[0]) > .8 {
		axis = matrix.Vec3Up()
	}
	u := axis.Cross(n).Normal()
	v := n.Cross(u)
	var gain matrix.Float
	for _, sphere := range [...]bool{false, true} {
		z, a := interleaveSample(x, y, sphere)
		o := p
		d := u.Scale(matrix.Cos(a)).Add(v.Scale(matrix.Sin(a))).Scale(matrix.Sqrt(z)).Add(n.Scale(matrix.Sqrt(1 - z)))
		if sphere {
			o = s.l.Position
			b := 1 - 2*z
			r := matrix.Sqrt(1 - b*b)
			d = matrix.Vec3{r * matrix.Cos(a), b, r * matrix.Sin(a)}
		}
		h, ok := s.geometry.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: 4e6}, false)
		if !ok || s.normals[h.Prim].Dot(d) >= 0 {
			continue
		}
		id := int(h.Prim)
		verts := s.faces[id].P
		y := verts[0].Add(verts[1].Subtract(verts[0]).Scale(h.U)).Add(verts[2].Subtract(verts[0]).Scale(h.V))
		hit := areaSample{face: id, p: y}
		pc, pl := bundlePDF(s.areaWorld, p, n, s.l, hit, true)
		if !(pc > 0) {
			continue
		}
		if sphere {
			if !(pl > 0) || !s.visible(p, hit) {
				continue
			}
		} else if pl > 0 && !s.visible(s.l.Position, hit) {
			pl = 0
		}
		weight := matrix.Float(pc / (pc + pl))
		gain += weight
		delta := s.l.Position.Subtract(y)
		r := delta.Length()
		if r == 0 {
			continue
		}
		cos := min(1, s.normals[id].Dot(delta.Scale(1/r)))
		if cos <= 0 {
			continue
		}
		origin := y.Add(s.lifts[id])
		if _, block := s.geometry.Intersect(tinybvh.Ray{Origin: origin, Direction: s.l.Position.Subtract(origin), Limit: 1}, true); block {
			continue
		}
		att := 1 / max(.0001, s.l.Constant+r*(s.l.Linear+r*s.l.Quadratic))
		light := s.l.Radiance.Scale(cos * att * (1 / math.Pi)).Multiply(s.rho(id, h.U, h.V)).Scale(weight)
		out[0].AddAssign(light)
		if s.hidden != nil && s.hidden.names[id] != "Vermilion" {
			out[1].AddAssign(light)
		}
	}
	for i := range out {
		out[i] = compactPublish(t, out[i].Shrink(max(1, gain)))
	}
	return
}

func (s *interleaveReplay) resolve(t *testing.T, q chartref.Query) (raw, filtered matrix.Vec3, count int) {
	r := s.raster
	v := r.view
	// Recover exact raster indices from the stored public probes without
	// assuming the rounded game view axes are orthogonal.
	d := visibleWorld(q.Position).Subtract(v.origin)
	scale := v.focal / d.Dot(v.right.Cross(v.down))
	x := int(math.Floor(d.Dot(v.down.Cross(v.forward))*scale + visibleWidth/2))
	y := int(math.Floor(d.Dot(v.forward.Cross(v.right))*scale + visibleHeight/2))
	if x < 0 || y < 0 || x >= visibleWidth || y >= visibleHeight || int(r.owner[y*visibleWidth+x]) != q.Face+1 {
		t.Fatal("public sample does not match raster owner", x, y, q)
	}
	a := s.pixel(t, q, x, y)
	count = 1
	raw = a[0].Subtract(a[1])
	for j := max(0, y-4); j < min(visibleHeight, y+4); j++ {
		for i := max(0, x-4); i < min(visibleWidth, x+4); i++ {
			at := j*visibleWidth + i
			if (i == x && j == y) || int(r.owner[at]) != q.Face+1 {
				continue
			}
			b := v.origin.Add(v.ray(i, j).Scale(r.depth[at]))
			p := matrix.NewVec3(b[0], b[1], b[2])
			if !s.guards.canShare(uint32(q.Face), q.Position, p) {
				continue
			}
			other := s.pixel(t, chartref.Query{Face: q.Face, Position: p}, i, j)
			for k := range a {
				a[k].AddAssign(other[k])
			}
			count++
		}
	}
	for i := range a {
		a[i] = compactPublish(t, a[i].Shrink(matrix.Float(count)))
	}
	return raw, a[0].Subtract(a[1]), count
}

// Same independent FP64 view used to choose the hidden Gallery patch.
func interleaveGalleryView(tick int) demandView {
	u := float64(tick-1) / 360
	pitch, yaw := -8*math.Pi/180, 0.
	if u > .34 && u < .84 {
		yaw = 155 * math.Pi / 180 * (1 - math.Cos(4*math.Pi*(u-.34))) / 2
	}
	eye := contactPoint{.8 * math.Sin(2*math.Pi*u), 1.55, 2.7 + .8*math.Cos(2*math.Pi*u)}
	forward := contactPoint{-math.Sin(yaw), math.Sin(pitch) * math.Cos(yaw), -math.Cos(pitch) * math.Cos(yaw)}
	right := forward.Cross(contactPoint{0, 1, 0}).Normal()
	return demandView{eye, right, forward.Cross(right), forward, 1280, 720, 360 / math.Tan(math.Pi/6), .05, 40}
}

func TestInterleaveReference(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" || matrix.FloatBits != 32 {
		t.Skip("requires public FP32 geometry")
	}
	t.Log("Mathematical raster centers, FP64 reference geometry, idealized ray ties. Unbounded current point only. Both half publications, 8x8 same-face window and packed guards. SE is direction noise of reference only.")
	var hidden [2]reflectorStats
	report := func(label string, tick int, stats [2]reflectorStats) {
		for j, arm := range []string{"raw", "filtered"} {
			a := stats[j]
			t.Logf("scene=%s tick=%d arm=%s probes=%d lost=%d/%d red=%.3f%% Y=%.3f%% NMAE=%.3f%% refSE=%.3f%%", label, tick, arm, a.queries, a.lost, a.positive, 100*a.got/a.ref, 100*a.err.estimate/a.err.truth, 100*a.err.absolute/a.err.truth, 100*a.err.noise/a.err.truth)
		}
	}
	screen := func(label string, s *interleaveReplay, v compactView) {
		sample := s.rho
		rays, reps, seed := 16384, 1, uint64(0xc5be3741)
		if s.hidden != nil {
			sample = s.hidden.delta
			rays, seed = 4096, 0xbd651a4+uint64(v.tick)
		} else if v.tick >= 213 || label == "slit" {
			rays, reps = 65536, 16
		}
		if s.l.ClusterRange != 0 || s.l.Kind != incident.PointSource {
			t.Fatal("expected unbounded point")
		}
		truth := make([]chartref.Estimate, len(v.probes))
		for k := range reps {
			ref, err := chartref.Evaluate(s.faces, []incident.Source{s.l}, sample, v.probes, rays, seed+uint64(k))
			if err != nil {
				t.Fatal(err)
			}
			for i, a := range ref {
				truth[i].RGB.AddAssign(a.RGB.Scale(1 / matrix.Float(reps)))
				se := a.StdErr.Scale(1 / matrix.Float(reps))
				truth[i].StdErr.AddAssign(se.Multiply(se))
			}
		}
		var stats [2]reflectorStats
		smallest, total, isolated := 64, 0, 0
		for i, q := range v.probes {
			for j, x := range truth[i].StdErr {
				truth[i].StdErr[j] = matrix.Sqrt(x)
			}
			rho := visibleAlbedo(q, s.faces[q.Face], &s.donors[q.Face])
			raw, filt, n := s.resolve(t, q)
			smallest, total = min(smallest, n), total+n
			if n == 1 {
				isolated++
			}
			for j, x := range [2]matrix.Vec3{raw, filt} {
				stats[j].add(truth[i], x, rho, v.weights[i], 0, 0)
				if s.hidden != nil {
					hidden[j].add(truth[i], x, rho, v.weights[i], 0, 0)
				}
			}
			if label == "slit" || s.hidden == nil && truth[i].RGB[0] > 0 && filt[0] == 0 {
				t.Logf("tick=%d probe=%d face=%d support=%d ref=%g SE=%g raw=%g filtered=%g", v.tick, i, q.Face, n, [3]matrix.Float(truth[i].RGB), [3]matrix.Float(truth[i].StdErr), [3]matrix.Float(raw), [3]matrix.Float(filt))
			}
		}
		t.Logf("scene=%s tick=%d support min=%d avg=%.2f isolated=%d", label, v.tick, smallest, float64(total)/float64(len(v.probes)), isolated)
		report(label, v.tick, stats)
	}
	for _, name := range []string{"nocturne", "gallery"} {
		parts := visibleParts(t, dir, name)
		faces, donors := visibleDonors(t, dir, name, parts)
		l, err := BuildCompact(parts, 512, 256, 4)
		if err != nil {
			t.Fatal(err)
		}
		world := newAreaWorld(t, faces, donors)
		r := newVisibleRaster(t, parts, l)
		s := &interleaveReplay{freshPool: &freshPool{areaWorld: world, geometry: chartref.Geometry{Tree: world.tree, Faces: faces}}, raster: r, guards: makeGuardProbe(t, parts, l)}
		if name == "gallery" {
			s.hidden = newReflectorWorld(t, dir)
			for _, pose := range balancePoses {
				if pose[1] == 0 {
					continue
				}
				tick := pose[0]
				s.l, _ = visibleLamp(name, tick)
				r.project(t, interleaveGalleryView(tick))
				probes, weights := s.hidden.patch(t, tick, pose[1], s.l, false)
				screen("hidden", s, compactView{tick, probes, weights})
			}
			report("hidden-all", 0, hidden)
			continue
		}
		base, detail := newVisibleSupport(t, parts, l), newVisibleDetail(t, parts, l)
		for _, tick := range []int{61, 91, 123, 124, 181, 213, 214} {
			s.l, _ = visibleLamp(name, tick)
			r.project(t, visibleTourView(name, tick))
			b, d := *base, *detail
			b.detail = &d
			pairs, weights, _ := r.samples(t, &b)
			v := compactView{tick: tick, weights: weights}
			for i := range weights {
				v.probes = append(v.probes, pairs[2*i])
			}
			screen(name, s, v)
			if tick == 181 {
				q := (&compactFixture{}).openingProbe(t, dir)
				screen("slit", s, compactView{tick, []chartref.Query{q}, []int{1}})
			}
		}
	}
}
