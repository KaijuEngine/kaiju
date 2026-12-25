//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/chartref"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/textures"
)

// fillReference isolates chart reconstruction from runtime sampling. Use
// only on fixed geometry and lights. Never share these samples with play.
func (s *surfaceGPU) fillReference(parts []charts.Placement, meshes []*skySurface, l charts.Layout, pixels []byte) error {
	if s.reference == nil || s.reference.failure != "" || s.scene == nil || len(parts) != len(meshes) || len(parts) != len(s.scene.objects) || len(pixels) != chartWidth*chartHeight*8 {
		return errors.New("invalid chart reference inputs")
	}
	if s.reference.count < 0 || s.reference.count > len(s.reference.values) {
		return errors.New("invalid chart reference light count")
	}
	clear(pixels)
	centers, err := charts.MapCenters(parts, l, chartWidth, chartHeight, false)
	if err != nil {
		return err
	}
	faces := make([]incident.Triangle, 0, len(l.FaceChart))
	donors := make([]surfaceDonor, 0, len(l.FaceChart))
	for i, part := range parts {
		m := meshes[i]
		mat := s.scene.objects[i].material
		if m == nil || len(m.rayUV) != len(part.Positions) || mat.base == nil || mat.orm == nil {
			return errors.New("chart reference requires opaque donors with UV, base and ORM inputs")
		}
		if mat.strength > 0 && mat.emission == nil {
			return errors.New("chart reference missing active emissive map")
		}
		for j := 0; j < len(part.Indices); j += 3 {
			var t incident.Triangle
			d := surfaceDonor{material: mat}
			for k, id := range part.Indices[j : j+3] {
				t.P[k] = part.Positions[id]
				d.uv[k] = m.rayUV[id]
				var c matrix.Color
				switch {
				case len(m.chartSource) == len(part.Positions):
					c = m.chartSource[id].Color
				case len(m.chartVertices) == len(part.Positions):
					c = matrix.Color(m.chartVertices[id].Color)
				default:
					return errors.New("chart reference requires original vertex paint")
				}
				d.paint[k] = matrix.Vec3{matrix.Float(c[0]) - 1, matrix.Float(c[1]) - 1, matrix.Float(c[2]) - 1}
			}
			faces = append(faces, t)
			donors = append(donors, d)
		}
	}
	queries := make([]chartref.Query, 0, centers.Valid)
	for _, p := range centers.Sites {
		if p.Valid && !p.Ambiguous {
			queries = append(queries, chartref.Query{Face: int(p.Face), Position: p.Position})
		}
	}
	count := s.reference.count
	samples := s.settings.Directions
	if samples < 2 || samples > 65536 || len(queries) > 64_000_000/samples/(count+1) {
		return errors.New("chart reference exceeds diagnostic ray limit")
	}
	values, err := chartref.EvaluateEmissive(faces, s.reference.values[:count], func(face int, u, v matrix.Float) matrix.Vec3 {
		return donors[face].reflectance(u, v)
	}, func(face int, u, v matrix.Float) matrix.Vec3 {
		return donors[face].emitted(u, v)
	}, queries, samples, 0xc5be3741)
	if err != nil {
		return err
	}
	var power, noise float64
	used, positive := 0, 0
	for i, p := range centers.Sites {
		if !p.Valid || p.Ambiguous {
			continue
		}
		v := values[used]
		used++
		if v.RGB != (matrix.Vec3{}) {
			positive++
		}
		for k, x := range v.RGB {
			h, ok := textures.PackHalf(float32(x))
			if !ok || x < 0 {
				return errors.New("invalid first-bounce chart reference")
			}
			binary.LittleEndian.PutUint16(pixels[i*8+2*k:], h)
			power += float64(x) * float64(x)
			noise += float64(v.StdErr[k]) * float64(v.StdErr[k])
		}
		binary.LittleEndian.PutUint16(pixels[i*8+6:], 0x3c00)
	}
	s.stats.Lights = count
	s.stats.Orders = 1
	// Packaged builds can suppress informational logs. A reference capture
	// needs the actual support count and uncertainty alongside the image.
	fmt.Fprintf(os.Stderr, "KAIJU_CHART_REFERENCE lights=%d samples=%d valid=%d unsupported=%d positive=%d rms=%.9g rmsStdErr=%.9g\n",
		count, samples, used, s.stats.Sites-used, positive, math.Sqrt(power/float64(3*used)), math.Sqrt(noise/float64(3*used)))
	return nil
}
