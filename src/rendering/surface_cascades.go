// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"

	"kaijuengine.com/rendering/gi/patches"
)

func (s SurfaceGISettings) transport() patches.Transport {
	return patches.Transport{MultiBounce: s.MultiBounce, SpatialFilter: s.SpatialFilter, TemporalFrames: s.TemporalFrames, DistanceFallback: s.DistanceFallback, DenoisePasses: s.DenoisePasses, WarmupMultiplier: s.WarmupMultiplier}
}

// Build from the immutable pre-culling snapshot. Keep native asset order
// so tinybvh primitive indices select the corresponding texture coordinates.
func (s *surfaceGPU) cascadeGrid(count int, reserve func(int) ([]uint32, error)) (patches.Grid, error) {
	if count < 1 || count > 1<<24 {
		return patches.Grid{}, errors.New("surface cache: unsupported primitive count")
	}
	materials := make([]patches.Material, len(s.scene.objects))
	tiles := map[*rayImage]*patches.Tile{}
	tile := func(img *rayImage) *patches.Tile {
		if img == nil {
			return nil
		}
		if tiles[img] == nil {
			tiles[img] = &patches.Tile{Width: img.width, Height: img.height, Pixels: img.pixels}
		}
		return tiles[img]
	}
	for i, o := range s.scene.objects {
		mesh, m := o.mesh, o.material
		if len(mesh.rayUV) != len(mesh.points) {
			return patches.Grid{}, errors.New("surface cache: missing receiver UV inputs")
		}
		materials[i] = patches.Material{Base: tile(m.base), ORM: tile(m.orm), Emissive: tile(m.emission), Tint: m.tint, Metal: m.metal, Strength: m.strength, Cutoff: m.cutoff, Opacity: m.opacity}
	}
	// The streaming path visits every triangle in order. A rigid cache
	// can skip an unchanged placement or revisit the start of a batch.
	object, first := 0, 0
	get := func(i int) (patches.Face, patches.MappedFace) {
		if i == 0 || i < first {
			object, first = 0, 0
		}
		for i-first >= len(s.scene.objects[object].mesh.indices)/3 {
			first += len(s.scene.objects[object].mesh.indices) / 3
			object++
		}
		o := s.scene.objects[object]
		mesh := o.mesh
		placement := skyObject{model: o.model}
		var f patches.Face
		m := patches.MappedFace{Material: object}
		for j := range 3 {
			id := mesh.indices[3*(i-first)+j]
			f.Points[j] = placement.point(mesh.points[id])
			m.UV[j] = mesh.rayUV[id]
		}
		return f, m
	}
	p := s.patches
	// Keep the bounded path free of a retained copy of the triangle stream.
	var cache *patches.RigidCache
	var resident *patches.Residency
	if !boundedPatchStorage {
		cache = &p.rigid
		resident = &p.resident
		// rayImage.updated clones pixels before modifying the first changed texel.
		resident.ImmutableTiles = true
	}
	grid, history, err := p.scene.MappedResident(count, p.volume, s.settings.Directions, uint32(s.settings.Mode), get, materials, reserve, s.settings.transport(), cache, resident)
	if err != nil {
		return patches.Grid{}, err
	}
	p.history = history
	return grid, nil
}
