// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

// Match the published writer's visibility. Each active volume can suppress
// the shared main-pass drawing independently of the currently inspected slot.
func plantMainPass(h *engine.Host, f *mt.Foliage) bool {
	if f.RuntimeVirtualTexture == "" {
		return true
	}
	switch f.MainPass {
	case "never":
		return false
	case "from-volume":
		for _, id := range f.RVTTargets() {
			if id != "" && response.RVTVolumeHidesPrimitives(h, id) {
				return false
			}
		}
	}
	return true
}

func (v *terrainViewport) syncPlantVisibility() {
	if v.mode != shaded || v.drag != nil || len(v.plantVisible) == 0 || v.w.session == nil {
		return
	}
	s := v.w.previewSession()
	if len(s.Doc.Foliage) != len(v.plantVisible) {
		v.overlayRevision++
		v.showPlants()
		return
	}
	for i := range s.Doc.Foliage {
		if v.plantVisible[i] != plantMainPass(v.w.Host, &s.Doc.Foliage[i]) {
			v.overlayRevision++
			v.showPlants()
			return
		}
	}
}

func writesProjection(f *mt.Foliage, asset string) bool {
	ids := f.RVTTargets()
	return asset != "" && slices.Contains(ids[:], asset)
}

// Shaded and RVT share placement transforms and viewport-region filtering.
func (v *terrainViewport) plantModels(s *mt.Session, enabled []bool) [][]matrix.Mat4 {
	models := make([][]matrix.Mat4, len(s.Doc.Foliage))
	region := v.activeRegion()
	for _, plant := range s.Placements {
		if !enabled[plant.Species] || region != nil && !region.includes(plant.Position) {
			continue
		}
		m := matrix.QuaternionFromEuler(plant.Rotation).ToMat4()
		m.Scale(plant.Scale)
		m.SetTranslation(plant.Position)
		models[plant.Species] = append(models[plant.Species], m)
	}
	return models
}

func (v *terrainViewport) plantCounts(s *mt.Session, asset string) (visible, writers int) {
	if len(s.Placements) == 0 {
		return
	}
	region := v.activeRegion()
	counts := make([]int, len(s.Doc.Foliage))
	for _, plant := range s.Placements {
		if region == nil || region.includes(plant.Position) {
			counts[plant.Species]++
		}
	}
	for i, count := range counts {
		f := &s.Doc.Foliage[i]
		if plantMainPass(v.w.Host, f) {
			visible += count
		}
		if writesProjection(f, asset) {
			writers += count
		}
	}
	return
}

func (v *terrainViewport) rvtPlants(asset string, volume *response.RVTVolume) ([]response.RVTPreviewInstances, error) {
	w := v.w
	s := w.previewSession()
	if len(s.Placements) == 0 {
		return nil, nil
	}
	enabled := make([]bool, len(s.Doc.Foliage))
	for i := range s.Doc.Foliage {
		enabled[i] = writesProjection(&s.Doc.Foliage[i], asset)
	}
	doc := authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
	var groups []response.RVTPreviewInstances
	remaining := mt.MaxTriangles
	for i, group := range v.plantModels(s, enabled) {
		if len(group) == 0 {
			continue
		}
		f := &s.Doc.Foliage[i]
		batch, err := rvtPlantGroup(w.Host, &doc, f, group, volume, &remaining)
		if err != nil {
			return nil, fmt.Errorf("foliage %q: %w", f.Name, err)
		}
		groups = append(groups, batch)
	}
	return groups, nil
}

func rvtPlantGroup(h *engine.Host, doc *authoring.Document, f *mt.Foliage, models []matrix.Mat4, volume *response.RVTVolume, remaining *int) (response.RVTPreviewInstances, error) {
	var zero response.RVTPreviewInstances
	key := f.Mesh
	if primitive, _, ok := doc.TerrainPrimitive(key); ok {
		key = primitive
	}
	vertices, indices, err := doc.Geometry(key)
	if err != nil {
		return zero, err
	}
	// The projection cache expands each visible placement into triangles.
	// Check the terrain mesh budget before allocating any expanded data.
	if len(indices)/3 > *remaining/len(models) {
		return zero, fmt.Errorf("RVT foliage exceeds %d triangles. Select a smaller preview region", mt.MaxTriangles)
	}
	*remaining -= len(models) * (len(indices) / 3)
	materialID, err := doc.TerrainMaterial(f.Material)
	if err != nil {
		return zero, err
	}
	mat, err := h.MaterialCache().Material(materialID)
	if err != nil {
		return zero, err
	}
	settings := terrainvt.WriterSettings{SortPriority: f.SortPriority, SkipMips: f.SkipMips, MinCoverage: f.MinCoverage}
	batch, err := response.NewRVTPreviewInstances(h, vertices, indices, mat, settings, models)
	if err != nil {
		return zero, err
	}
	// Include tall foliage in the same fitted projection as the terrain.
	local := matrix.NewVec3MinMax()
	for _, vertex := range vertices {
		local.Min = matrix.Vec3Min(local.Min, vertex.Position)
		local.Max = matrix.Vec3Max(local.Max, vertex.Position)
	}
	box := geometry.AABBFromMinMax(local.Min, local.Max)
	for _, model := range models {
		world := box.Transform(model)
		volume.Minimum = matrix.Vec3Min(volume.Minimum, world.Min())
		volume.Maximum = matrix.Vec3Max(volume.Maximum, world.Max())
	}
	return batch, nil
}
