// Copyright (c) 2015-present Brent Farris. MIT License.

// This is the only file that calls the production transport package.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

func fp(v vec) matrix.Vec3 { return matrix.NewVec3(v[0], v[1], v[2]) }

// Reconstruct gallery.py's grouped OBJ and its two-triangle fan, with
// vertex coordinates and object translations separately converted to FP32.
func (s *scene) triangles() []incident.Triangle {
	var faces []incident.Triangle
	for _, b := range s.Parts {
		for k := range 3 {
			u, v := (k+1)%3, (k+2)%3
			for _, side := range []float64{-1, 1} {
				var p [4]matrix.Vec3
				for i, xy := range [4][2]float64{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
					var corner vec
					corner[k], corner[u], corner[v] = side, side*xy[0], xy[1]
					p[i] = fp(b.Center).Add(fp(b.Size.Multiply(corner).Scale(.5)))
				}
				for j := 1; j <= 2; j++ {
					faces = append(faces, incident.Triangle{P: [3]matrix.Vec3{p[0], p[j], p[j+1]}})
				}
			}
		}
	}
	return faces
}

type material struct {
	UV    [3]matrix.Vec2
	Tint  matrix.Vec3
	Metal matrix.Float
}

func (s *scene) materials() []material {
	var rows []material
	for _, b := range s.Parts {
		m := s.Materials[b.Finish]
		for k := range 3 {
			u, v := matrix.Float(b.Size[(k+1)%3]), matrix.Float(b.Size[(k+2)%3])
			for range 2 {
				rows = append(rows,
					material{[3]matrix.Vec2{{}, {u, 0}, {u, v}}, fp(m.Tint), matrix.Float(m.Metal)},
					material{[3]matrix.Vec2{{}, {u, v}, {0, v}}, fp(m.Tint), matrix.Float(m.Metal)})
			}
		}
	}
	return rows
}

// Reconstruct the piecewise linear function at a known world point without
// using renderer selection, fragment derivatives or the spatial directory.
func (s *scene) read(p probe, values []matrix.Vec3, levels []uint8) vec {
	k, u, v, side := axes(p.face)
	b := &s.Parts[p.id]
	x, y := uv(b, p.face, p.point)
	x /= b.Size[u]
	y /= b.Size[v]
	face := 12*p.id + 4*k
	if side > 0 {
		face += 2
	}
	if x >= y {
		x -= y
	} else {
		face++
		y -= x
	}
	offset := 0
	for _, n := range levels[:face] {
		offset += gi.Stride(int(n))
	}
	n := int(levels[face])
	x, y = x*float64(n), y*float64(n)
	i, j := int(math.Floor(x)), int(math.Floor(y))
	if i+j >= n {
		if i > 0 {
			i--
		} else {
			j--
		}
	}
	f, g := x-float64(i), y-float64(j)
	at := func(i, j int) vec {
		a := values[offset+gi.Index(n, i, j)]
		return vec{float64(a[0]), float64(a[1]), float64(a[2])}
	}
	if f+g > 1 && i+j < n-1 {
		return at(i+1, j+1).Scale(f + g - 1).Add(at(i+1, j).Scale(1 - g)).Add(at(i, j+1).Scale(1 - f))
	}
	return at(i, j).Scale(1 - f - g).Add(at(i+1, j).Scale(f)).Add(at(i, j+1).Scale(g))
}

// Both triangles parameterize a square. Reject the entire chart when a
// single diagonal sample disagrees. No donor value may be averaged away.
func diagonal(values []matrix.Vec3, offset, n int) int {
	bad := 0
	for k := 0; k <= n; k++ {
		if values[offset+gi.Index(n, 0, k)] != values[offset+gi.Stride(n)+gi.Index(n, k, 0)] {
			bad++
		}
	}
	return bad
}

func (s *scene) bilinear(p probe, values []matrix.Vec3, levels []uint8) (vec, int) {
	k, u, v, side := axes(p.face)
	first := p.id*12 + 4*k
	if side > 0 {
		first += 2
	}
	offset := 0
	for _, level := range levels[:first] {
		offset += gi.Stride(int(level))
	}
	n := int(levels[first])
	if levels[first] != levels[first+1] {
		return vec{}, n + 1
	}
	if bad := diagonal(values, offset, n); bad != 0 {
		return vec{}, bad
	}
	b := &s.Parts[p.id]
	x, y := uv(b, p.face, p.point)
	x = x * float64(n) / b.Size[u]
	y = y * float64(n) / b.Size[v]
	i, j := min(int(x), n-1), min(int(y), n-1)
	f, g := x-float64(i), y-float64(j)
	at := func(i, j int) vec {
		var tap matrix.Vec3
		if i >= j {
			tap = values[offset+gi.Index(n, i-j, j)]
		} else {
			tap = values[offset+gi.Stride(n)+gi.Index(n, i, j-i)]
		}
		return vec{float64(tap[0]), float64(tap[1]), float64(tap[2])}
	}
	a := at(i, j).Scale(1 - f).Add(at(i+1, j).Scale(f))
	c := at(i, j+1).Scale(1 - f).Add(at(i+1, j+1).Scale(f))
	return a.Scale(1 - g).Add(c.Scale(g)), 0
}

func (s *scene) inputs(authored bool) ([]incident.Triangle, func(int, matrix.Float, matrix.Float) matrix.Vec3, error) {
	faces := s.triangles()
	materials := s.materials()
	sample := func(id int, u, v matrix.Float) matrix.Vec3 {
		m := materials[id]
		t := matrix.Float(1)
		if s.Parts[id/12].Finish == "Limestone" {
			p := m.UV[1].Scale(u).Add(m.UV[2].Scale(v))
			t = matrix.Float(s.limestone(float64(p[0]), float64(p[1])))
		}
		return m.Tint.Scale(t).Scale(.96).Scale(1 - m.Metal)
	}
	// Match both runtime JSON snapshots from verify/dump.py.
	if authored {
		wire, err := json.Marshal(materials)
		if err != nil {
			return nil, nil, err
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(wire))
		if digest != "f50872303bc87bc9aede75943ca10fc70c8c8b0e70ab959a79dde4216e16070a" {
			return nil, nil, fmt.Errorf("reconstructed materials differ from runtime: %s", digest)
		}
		fmt.Println("  runtime material hash matched", digest)
		wire, err = json.Marshal(faces)
		if err != nil {
			return nil, nil, err
		}
		digest = fmt.Sprintf("%x", sha256.Sum256(wire))
		if digest != "8deea71e805c62924cd12b5bd03f31ad0a02061ba672c64bcd850441439bbd4f" {
			return nil, nil, fmt.Errorf("reconstructed faces differ from the runtime snapshot: %s", digest)
		}
		fmt.Println("  runtime geometry hash matched", digest)
	}
	return faces, sample, nil
}

func (s *scene) compare(probes []probe, authored, area, compact bool) error {
	faces, sample, err := s.inputs(authored)
	if err != nil {
		return err
	}
	for layout, n := range []uint8{6, 13, 0, 0} {
		areaArm := layout == 3
		if areaArm && !area && !compact {
			break
		}
		levels := make([]uint8, len(faces))
		var field *incident.Field
		var err error
		if n == 0 {
			levels, err = incident.AdaptiveLevels(faces)
			if err == nil && areaArm && compact {
				field, err = incident.NewRefinedLevels(faces, levels, 168, sample)
			} else if err == nil && areaArm {
				field, err = incident.NewAreaLevels(faces, levels, 168, sample)
			} else if err == nil {
				field, err = incident.NewSampledLevels(faces, levels, 32, sample)
			}
		} else {
			for j := range levels {
				levels[j] = n
			}
			field, err = incident.NewSampled(faces, int(n), 32, sample)
		}
		if err != nil {
			return err
		}
		sites := 0
		for _, level := range levels {
			sites += gi.Stride(int(level))
		}
		for arm := range 2 {
			j := 2*layout + arm
			bad := map[int]bool{}
			if arm == 1 {
				if err := field.ShareDonors(.35); err != nil {
					return err
				}
			}
			var packed *incident.Field
			if areaArm && compact && arm == 1 {
				var start, end runtime.MemStats
				runtime.ReadMemStats(&start)
				packed, err = incident.NewCompactLevels(faces, levels, 168, sample, .35, true)
				runtime.ReadMemStats(&end)
				if err != nil {
					return err
				}
				fmt.Printf("  compact constructor Go allocation delta=%d bytes\n", end.TotalAlloc-start.TotalAlloc)
			}
			for i, p := range probes {
				l := p.lamp()
				position := fp(l.p)
				position[2] = 2.1 + 1.25*matrix.Sin(4*matrix.Deg2Rad(180)*(matrix.Float(p.frame-1)/360))
				points := []incident.Point{{Position: position, Radiance: matrix.Vec3One().Scale(matrix.Float(l.power)),
					Constant: matrix.Float(l.constant), Linear: matrix.Float(l.linear), Quadratic: matrix.Float(l.quadratic)}}
				values, _, err := field.Update(points)
				if err != nil {
					return err
				}
				if packed != nil {
					got, _, err := packed.Update(points)
					if err != nil {
						return err
					}
					if packed.Donors() != field.Donors() || !slices.Equal(got, values) {
						return fmt.Errorf("compact mismatch at %s frame %d", p.name, p.frame)
					}
					values = got
				}
				if len(values) != sites {
					return fmt.Errorf("got %d of %d sites", len(values), sites)
				}
				probes[i].candidate[j] = s.read(p, values, levels)
				probes[i].filtered[j], probes[i].mismatch[j] = s.bilinear(p, values, levels)
				offset := 0
				for q := 0; q < len(faces); q += 2 {
					if levels[q] != levels[q+1] || diagonal(values, offset, int(levels[q])) > 0 {
						bad[q/2] = true
					}
					offset += gi.Stride(int(levels[q])) + gi.Stride(int(levels[q+1]))
				}
			}
			fmt.Printf("  %s sites=%d donors=%d mismatched quads=%d/%d", labels[j], sites, field.Donors(), len(bad), len(faces)/2)
			for q := 0; q < len(faces)/2; q++ {
				if bad[q] {
					fmt.Printf(" %s/%s", s.Parts[q/6].Name, [6]string{"-X", "+X", "-Y", "+Y", "-Z", "+Z"}[q%6])
				}
			}
			if packed != nil {
				fmt.Printf(" retainedBytes=%d denseBytes=%d matchedVectors=%d", packed.Bytes(), field.Bytes(), sites*len(probes))
			} else if areaArm {
				fmt.Printf(" retainedBytes=%d", field.Bytes())
			}
			fmt.Println()
		}
		if authored && !areaArm && field.Donors() != [3]int{8522, 13705, 7512}[layout] {
			return fmt.Errorf("donor count mismatch for %s", labels[2*layout+1])
		}
	}
	return nil
}
