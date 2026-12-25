//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
)

// firstHitInputs uses the complete original surfaces resolved on the render
// thread by prepareChartData. Preserve placement and primitive order even
// for objects outside the camera frustum. The old triangles() path has a
// smaller limit and does not capture paint on large or virtual meshes.
//
// firsthit.Prepare validates and copies the returned inputs, including the
// borrowed immutable rayImage pixels. A reusable batch belongs to this
// exact snapshot. The caller must recheck snapshot identity and staleDonor
// before using the batch, including after any queued raw image writes.
func (s *surfaceSnapshotGI) firstHitInputs(surfaces []*skySurface) ([]incident.Triangle, []firsthit.MaterialFace, error) {
	if s == nil || len(s.objects) == 0 || len(s.objects) > 4096 || len(s.objects) != len(surfaces) || s.skipped != 0 {
		return nil, nil, errors.New("first-hit needs all captured surface placements")
	}
	if s.failure != "" {
		return nil, nil, errors.New(s.failure)
	}
	vertices, count := 0, 0
	for i, m := range surfaces {
		if m == nil || len(m.points) == 0 || len(m.points) > 3*65536-vertices || len(m.indices) == 0 ||
			len(m.indices)%3 != 0 || len(m.indices)/3 > 65536-count {
			return nil, nil, errors.New("invalid first-hit mesh or capacity")
		}
		o := &s.objects[i]
		if a := o.source; a != nil {
			if a.original == nil || m != a.original.sky || len(m.indices)/3 != a.sourceTriangles {
				return nil, nil, errors.New("first-hit needs original virtual mesh")
			}
		} else if o.mesh != m {
			return nil, nil, errors.New("first-hit placement mesh changed")
		}
		if len(m.rayUV) != len(m.points) || len(m.chartSource) != len(m.points) && len(m.chartVertices) != len(m.points) {
			return nil, nil, errors.New("first-hit needs original UV and vertex paint")
		}
		vertices += len(m.points)
		count += len(m.indices) / 3
	}
	tiles := make(map[*rayImage]*firsthit.Tile)
	tile := func(img *rayImage) *firsthit.Tile {
		if existing := tiles[img]; existing != nil {
			return existing
		}
		// A ray tile can be a reduced image. Refuse those for this
		// comparison, even when a valid smaller image is available.
		if img == nil || img.width != img.sourceWidth || img.height != img.sourceHeight ||
			img.width < 1 || img.height < 1 || img.width > rayTileSide || img.height > rayTileSide ||
			len(img.pixels) != img.width*img.height || img.rawWrite == nil || img.rawWrite.Load() {
			return nil
		}
		t := &firsthit.Tile{Width: img.width, Height: img.height, Pixels: img.pixels}
		tiles[img] = t
		return t
	}
	sets := make(map[surfaceMaterial]*firsthit.Material)
	faces := make([]incident.Triangle, count)
	materials := make([]firsthit.MaterialFace, count)
	at := 0
	for i, m := range surfaces {
		o := &s.objects[i]
		src := o.material
		mat := sets[src]
		if mat == nil {
			mat = &firsthit.Material{Tint: src.tint, Metal: src.metal, Strength: src.strength,
				Base: tile(src.base), ORM: tile(src.orm)}
			if src.strength > 0 {
				mat.Emission = tile(src.emission)
			}
			if mat.Base == nil || mat.ORM == nil || mat.Strength > 0 && mat.Emission == nil {
				return nil, nil, errors.New("first-hit needs current, full-resolution base, ORM and active emission maps")
			}
			sets[src] = mat
		}
		placement := skyObject{model: o.model}
		for j := 0; j < len(m.indices); j += 3 {
			d := &materials[at]
			d.Material = mat
			for k, id := range m.indices[j : j+3] {
				if id >= uint32(len(m.points)) {
					return nil, nil, errors.New("invalid first-hit triangle index")
				}
				faces[at].P[k] = placement.point(m.points[id])
				d.UV[k] = m.rayUV[id]
				var color matrix.Color
				if len(m.chartSource) == len(m.points) {
					color = m.chartSource[id].Color
				} else {
					color = matrix.Color(m.chartVertices[id].Color)
				}
				d.Paint[k] = matrix.Vec3{matrix.Float(color[0]), matrix.Float(color[1]), matrix.Float(color[2])}
			}
			at++
		}
	}
	if s.staleDonor() {
		return nil, nil, errors.New("first-hit donor changed during capture")
	}
	return faces, materials, nil
}
