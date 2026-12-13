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
	mesh                 *Mesh
	models               []matrix.Mat4
	index                *scene_visibility.Index
	minPixels, maxPixels matrix.Float
}

func NewStaticInstances(mesh *Mesh, models []matrix.Mat4) (*StaticInstances, error) {
	if mesh == nil {
		return nil, fmt.Errorf("missing static mesh")
	}
	return NewStaticInstanceLOD(mesh, models, mesh.Bounds(), 0, 0)
}

// NewStaticInstanceLOD uses the same full prototype bounds for every
// section and tier. Adjacent bands share an exclusive upper / inclusive
// lower threshold in pixels. Zero upper threshold means full detail.
func NewStaticInstanceLOD(mesh *Mesh, models []matrix.Mat4, bounds geometry.AABB, minPixels, maxPixels matrix.Float) (*StaticInstances, error) {
	if minPixels < 0 || (maxPixels != 0 && maxPixels <= minPixels) {
		return nil, fmt.Errorf("invalid static detail band")
	}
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
	index, err := scene_visibility.BuildFrom(len(models), func(i int) scene_visibility.Placement {
		box := bounds.Transform(models[i])
		return scene_visibility.Placement{Center: box.Center, Extent: box.Extent}
	})
	if err != nil {
		return nil, err
	}
	return &StaticInstances{mesh: mesh, models: slices.Clone(models), index: index, minPixels: minPixels, maxPixels: maxPixels}, nil
}

// StaticInstanceStats reports camera draws only. Visible is read from the last
// completed slot and can lag the displayed frame. Shadows have separate cuts.
type StaticInstanceStats struct {
	Placements, Visible, IndirectDraws, DirectDraws, Dispatches int
	// Occluded counts sections passing frustum and LOD tests but hidden
	// by a matching static depth history, from the same slot as Visible.
	Occluded int
}

type staticInstanceView struct {
	chunks []staticInstanceChunk
	cpu    *scene_visibility.View
	other  *scene_visibility.View
}

type staticInstanceKey struct {
	casterFrusta
	detail     scene_visibility.DetailBand
	depth      staticDepthPush
	indexCount uint32
	direct     bool
}

type staticDepthPush struct {
	clip          [16]float32
	width, height uint32
}

func staticHistory(f *depthFrame) staticDepthPush {
	if f == nil {
		return staticDepthPush{}
	}
	k := &f.key
	p := staticDepthPush{width: uint32(k.width), height: uint32(k.height)}
	for i, v := range matrix.Mat4Multiply(k.camera, k.projection) {
		p.clip[i] = float32(v)
	}
	return p
}
