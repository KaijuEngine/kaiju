// Copyright (c) 2015-present Brent Farris. MIT License.

package engine_entity_data_material

import (
	"errors"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
)

// RVTVolumeHidesPrimitives is a read-only query on the host's main thread.
func RVTVolumeHidesPrimitives(host *engine.Host, asset string) bool {
	if entry, ok := terrainVolumes.Load(volumeKey{host, asset, true}); ok {
		v := entry.(*terrainVolume)
		return v.hidePrimitives && v.volume != nil && v.volume.IsActive()
	}
	return false
}

// RVTPreviewInstances is an immutable snapshot for an isolated editor volume.
// Decode the geometry and compile the material once per instanced mesh.
type RVTPreviewInstances struct {
	writer volumeParticipant
	models []matrix.Mat4
}

func NewRVTPreviewInstances(host *engine.Host, vertices []rendering.Vertex, indices []uint32, mat *rendering.Material, settings terrainvt.WriterSettings, models []matrix.Mat4) (RVTPreviewInstances, error) {
	if len(models) == 0 {
		return RVTPreviewInstances{}, errors.New("no RVT preview instances")
	}
	if err := settings.Validate(); err != nil {
		return RVTPreviewInstances{}, err
	}
	source, err := writerTriangles(vertices, indices)
	if err != nil {
		return RVTPreviewInstances{}, err
	}
	m := volumeParticipant{active: true, source: source, settings: settings, mat: mat}
	if mat != nil && mat.Shader != nil {
		m.draw = mat.Shader.NewPropertyDrawInstance()
	}
	if err := m.compile(host); err != nil {
		return RVTPreviewInstances{}, err
	}
	return RVTPreviewInstances{writer: m, models: slices.Clone(models)}, nil
}

// Keep per-instance bounds for MinCoverage. The private cache and all
// placement keys die together when a new snapshot replaces this volume.
func (v *terrainVolume) projectPreview() error {
	for _, group := range v.preview {
		m := group.writer
		for _, model := range group.models {
			m.id, m.world = pairID.Add(1), model
			if err := m.project(v.cache); err != nil {
				return err
			}
		}
	}
	return nil
}
