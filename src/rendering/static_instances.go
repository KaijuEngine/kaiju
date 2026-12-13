package rendering

import (
	"fmt"
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

// StaticInstances is an immutable set of world placements for one mesh.
// A single Drawing supplies the material, lifetime and shared shader properties.
// Large sets are partitioned into spatial chunks to fit storage bindings.
// Refinable meshes use ordinary drawings for per-placement detail selection.
type StaticInstances struct {
	mesh   *Mesh
	models []matrix.Mat4
	index  *scene_visibility.Index
}

func NewStaticInstances(mesh *Mesh, models []matrix.Mat4) (*StaticInstances, error) {
	if mesh == nil || len(models) == 0 {
		return nil, fmt.Errorf("static instances require a mesh and at least one transform")
	}
	if a := mesh.virtual; a != nil {
		for i := range a.h.Groups {
			if !a.h.Root(i) {
				return nil, fmt.Errorf("static instances require a fixed topology or all-root hierarchy")
			}
		}
	}
	bounds := mesh.Bounds()
	index, err := scene_visibility.BuildFrom(len(models), func(i int) scene_visibility.Placement {
		box := bounds.Transform(models[i])
		return scene_visibility.Placement{Center: box.Center, Extent: box.Extent}
	})
	if err != nil {
		return nil, err
	}
	return &StaticInstances{mesh: mesh, models: slices.Clone(models), index: index}, nil
}

// StaticInstanceStats reports camera draws only. Visible is read from the last
// completed slot and can lag the displayed frame. Shadows have separate cuts.
type StaticInstanceStats struct {
	Placements, Visible, IndirectDraws, DirectDraws, Dispatches int
}

type staticInstanceView struct {
	chunks []staticInstanceChunk
	cpu    *scene_visibility.View
}

type staticInstanceKey struct {
	frustum    geometry.Frustum
	indexCount uint32
	direct     bool
}
