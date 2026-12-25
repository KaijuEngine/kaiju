//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"fmt"
	"math"
	"math/bits"
	"os"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

// WindowSurvey compares the original first hits with an optimistic exact
// rectangular occluder set. It is deliberately separate from publication.
// Neither BVH nor any sampled value may be used to render a frame.
type WindowSurvey struct {
	all, walls        *tinybvh.BVH
	faces             []incident.Triangle
	mask              []bool
	n, lift           []matrix.Vec3
	receivers, donors []windowPoint
	packet            *packetWork
}

type windowPoint struct {
	p    matrix.Vec3
	face uint32
}

func SurveyWindows(faces []incident.Triangle, receivers, donors []Query) (*WindowSurvey, error) {
	s := &WindowSurvey{faces: faces, mask: WindowBarriers(faces)}
	var full, rect []matrix.Vec3
	for i, f := range faces {
		full = append(full, f.P[:]...)
		if s.mask[i] {
			rect = append(rect, f.P[:]...)
		}
		n := f.P[1].Subtract(f.P[0]).Cross(f.P[2].Subtract(f.P[0])).Normal()
		extent := matrix.Vec3Max(f.P[0].Abs(), f.P[1].Abs(), f.P[2].Abs())
		s.n = append(s.n, n)
		s.lift = append(s.lift, n.Scale(max(1e-6, 16*0x1p-23*n.Abs().Dot(extent))))
	}
	var err error
	options := tinybvh.Options{Layout: tinybvh.Wide8, Workers: 4}
	if s.all, err = tinybvh.New(full, nil, options); err != nil {
		return nil, err
	}
	if len(rect) > 0 {
		if s.walls, err = tinybvh.New(rect, nil, options); err != nil {
			return nil, err
		}
	}
	points := func(queries []Query) []windowPoint {
		seen := make(map[windowPoint]bool)
		var out []windowPoint
		for _, q := range queries {
			f := faces[q.Face].P
			p := windowPoint{f[0].Add(f[1].Subtract(f[0]).Scale(q.U)).Add(f[2].Subtract(f[0]).Scale(q.V)), q.Face}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
		return out
	}
	s.receivers, s.donors = points(receivers), points(donors)
	if os.Getenv("KAIJU_GI_WINDOW_PACKETS") == "1" {
		w := &packetWork{lo: full[0], hi: full[0], angular: make([]uint64, 0, packetChunk), spatial: make([]uint64, 0, packetChunk)}
		for _, p := range full {
			w.lo = matrix.Vec3Min(w.lo, p)
			w.hi = matrix.Vec3Max(w.hi, p)
		}
		s.packet = w
	}
	fmt.Fprintf(os.Stderr, "WINDOW_BUILD faces=%d paired=%d sites=%d unique=%d donors=%d uniqueDonors=%d\n", len(faces), len(rect)/3, len(receivers), len(s.receivers), len(donors), len(s.donors))
	return s, nil
}

type windowCounts struct {
	facing, pruned, rejected, lit, lost int
}

func (s *WindowSurvey) shadow(c *windowCounts, q windowPoint, lamp matrix.Vec3) {
	if s.n[q.face].Dot(lamp.Subtract(q.p)) <= 0 {
		return
	}
	c.facing++
	p := q.p.Add(s.lift[q.face])
	r := tinybvh.Ray{Origin: p, Direction: lamp.Subtract(p), Limit: 1}
	wall := s.walls != nil && s.walls.IsOccluded(r)
	blocked := s.all.IsOccluded(r)
	if s.packet != nil {
		s.packet.add(p, lamp, blocked)
	}
	if wall {
		c.pruned++
		if !blocked {
			c.lost++
		}
	} else if blocked {
		c.rejected++
	} else {
		c.lit++
	}
}

// Measure fixed receiver quadrature and a separate reusable lamp pool.
// Centre-in-frustum counts are descriptive only. Visible support can
// extend well beyond an atlas sample. Do not cull the actual atlas here.
func (s *WindowSurvey) Measure(view, projection matrix.Mat4, camera matrix.Vec4, lights []incident.Source) {
	if len(lights) != 1 || lights[0].Kind != incident.PointSource || lights[0].Radiance == (matrix.Vec3{}) {
		fmt.Fprintln(os.Stderr, "WINDOW_LIGHT inactive")
		return
	}
	lamp := lights[0].Position
	eye := matrix.Vec3{camera[0], camera[1], camera[2]}
	var pool, paths windowCounts
	for _, q := range s.donors {
		s.shadow(&pool, q, lamp)
	}
	if s.packet != nil {
		s.packet.report("pool")
	}
	var active []int
	for i, q := range s.receivers {
		if s.n[q.face].Dot(eye.Subtract(q.p)) <= 0 {
			continue
		}
		clip := matrix.Mat4MultiplyVec4(projection, matrix.Mat4MultiplyVec4(view, q.p.AsVec4()))
		if clip[3] > 0 && matrix.Abs(clip[0]) <= clip[3] && matrix.Abs(clip[1]) <= clip[3] && clip[2] >= 0 && clip[2] <= clip[3] {
			active = append(active, i)
		}
	}
	const rays = 32
	var sampled, hits, residual, lost, positive, unpairedLit int
	limit := min(256, len(active))
	if s.packet != nil {
		limit = min(8192, len(active))
	}
	for j := range limit {
		id := active[(2*j+1)*len(active)/(2*limit)]
		q := s.receivers[id]
		o := q.p.Add(s.lift[q.face])
		if s.all.IsOccluded(tinybvh.Ray{Origin: o, Direction: eye.Subtract(o), Limit: 1}) {
			continue
		}
		sampled++
		n := s.n[q.face]
		axis := matrix.Vec3{1, 0, 0}
		if matrix.Abs(n[0]) > .8 {
			axis = matrix.Vec3Up()
		}
		u := axis.Cross(n).Normal()
		v := n.Cross(u)
		before, valid := paths.lit, paths.facing-paths.pruned
		for k := range rays {
			z := (float64(k) + .5) / rays
			phi := 2 * math.Pi * (float64(bits.Reverse32(uint32(k))^uint32(id)*0x9e3779b9) + .5) * 0x1p-32
			a, b := math.Sincos(phi)
			d := u.Scale(matrix.Float(b * math.Sqrt(z))).Add(v.Scale(matrix.Float(a * math.Sqrt(z)))).Add(n.Scale(matrix.Float(math.Sqrt(1 - z))))
			h, ok := s.all.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax})
			if !ok {
				continue
			}
			hits++
			if !s.mask[h.Prim] {
				residual++
			}
			if s.n[h.Prim].Dot(d) >= 0 {
				continue
			}
			f := s.faces[h.Prim].P
			p := f[0].Add(f[1].Subtract(f[0]).Scale(h.U)).Add(f[2].Subtract(f[0]).Scale(h.V))
			prev := paths.lit
			s.shadow(&paths, windowPoint{p, h.Prim}, lamp)
			if paths.lit != prev && !s.mask[h.Prim] {
				unpairedLit++
			}
		}
		if paths.lit != before {
			positive++
		} else if paths.facing-paths.pruned > valid {
			lost++
		}
	}
	if s.packet != nil {
		s.packet.report("paths")
	}
	fmt.Fprintf(os.Stderr, "WINDOW_LIGHT pos=%v rows=%d sampled=%d rays=%d hits=%d residual=%d unpairedLit=%d pool=%d,%d,%d,%d,%d paths=%d,%d,%d,%d,%d positive=%d falsePositiveRows=%d\n", lamp, len(active), sampled, rays*sampled, hits, residual, unpairedLit, pool.facing, pool.pruned, pool.rejected, pool.lit, pool.lost, paths.facing, paths.pruned, paths.rejected, paths.lit, paths.lost, positive, lost)
}
