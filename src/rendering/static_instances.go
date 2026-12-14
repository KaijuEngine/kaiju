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
	shadowSections       [MaxCascades]*Mesh
	models               []matrix.Mat4
	index                *scene_visibility.Index
	packed               []scene_visibility.CellBatch
	ordered              bool
	pages                *staticBand
	ranges               *staticRanges
	minPixels, maxPixels matrix.Float
	bounds               geometry.AABB
	shadowStretch        matrix.Float
	affine               bool
	earlyDepth           bool
	maskedDepth          bool
	depthSamples         []geometry.AABB
}

// SetShadowSection selects a different immutable mesh for one directional
// cascade. Configure the placed section before registering the drawing.
// Use the same local coordinates and opacity material. The shared prototype
// bounds must enclose every replacement for correct cascade edge culling.
func (s *StaticInstances) SetShadowSection(cascade int, section StaticSection) {
	m := section.mesh
	if s.pages == nil || !s.affine || m == nil || m.dynamic || m.virtual != nil {
		panic("shadow section requires an affine paged field and fixed mesh")
	}
	s.shadowSections[cascade] = m
}

func (s *StaticInstances) shadowSection(cascade uint8) *StaticInstances {
	if s == nil || s.shadowSections[cascade] == nil {
		return s
	}
	// Share placement IDs, pages and bands. The new mesh supplies its own
	// draw count and damage bounds, including on shared GPU classifications.
	return (StaticSection{mesh: s.shadowSections[cascade]}).Place(s)
}

// SetMaskedFrontToBack opts an opaque PBR cutout field into approximate
// camera-depth ordering. Configure before registration. The draw remains
// indivisible, so even a large GPU-compacted field needs only one sort key.
func (s *StaticInstances) SetMaskedFrontToBack(enabled bool) {
	if !enabled {
		s.depthSamples = nil
		return
	}
	// Sample evenly across the spatial tree's leaf order. Only the ordering
	// hint uses these bounds. Actual culling and LOD still run on every box.
	ids := s.index.PlacementIDs()
	n := min(len(ids), 32)
	s.depthSamples = make([]geometry.AABB, n)
	for i := range n {
		j := (2*i + 1) * len(ids) / (2 * n)
		s.depthSamples[i] = s.bounds.Transform(s.models[ids[j]])
	}
}

// SetMaskedDepthPrepass opts this field into an alpha-tested depth draw
// before ordinary masked PBR shading. Configure before registration and
// enable KAIJU_MASKED_PREPASS at startup to build the optional pipeline.
func (s *StaticInstances) SetMaskedDepthPrepass(enabled bool) {
	s.maskedDepth = enabled
}

// SetDepthOccluder keeps this field out of the late Hi-Z dispatches.
// Submit it ahead of the occlusion candidates to contribute depth. Configure
// it before registration, while the placement set is still private.
func (s *StaticInstances) SetDepthOccluder(early bool) {
	s.earlyDepth = early
}

// EnableRangeCulling builds finer frustum bounds before mesh upload. Use
// only for immutable triangle lists whose vertex shader applies the model
// matrix without displacement. Small meshes and dense fields stay on the
// regular GPU instance path. Call before submitting the drawing.
func (s *StaticInstances) EnableRangeCulling() bool {
	if s.pages != nil {
		// Paged views own only a mapped header and a GPU-compacted stream.
		return false
	}
	if s.ranges != nil {
		return true
	}
	m := s.mesh
	if m == nil || m.dynamic || m.virtual != nil || len(m.pendingIndexes) < 3*4096 || len(s.models) > 512 {
		return false
	}
	s.ranges = newStaticRanges(m.pendingVerts, m.pendingIndexes)
	return s.ranges != nil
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
	return newStaticInstanceLOD(mesh, models, bounds, minPixels, maxPixels, false)
}

// NewSpatiallyOrderedLOD is for spatially sorted, streamed placements. Preserve
// the supplied order and prepare dense source records once on the loading
// thread for reuse by every material section, camera and shadow cascade.
func NewSpatiallyOrderedLOD(mesh *Mesh, models []matrix.Mat4, bounds geometry.AABB, minPixels, maxPixels matrix.Float) (*StaticInstances, error) {
	return newStaticInstanceLOD(mesh, models, bounds, minPixels, maxPixels, true)
}

func newStaticInstanceLOD(mesh *Mesh, models []matrix.Mat4, bounds geometry.AABB, minPixels, maxPixels matrix.Float, ordered bool) (*StaticInstances, error) {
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
	affine := true
	var stretch matrix.Float
	build := scene_visibility.BuildFrom
	if ordered {
		build = scene_visibility.BuildSpatiallyOrdered
	}
	index, err := build(len(models), func(i int) scene_visibility.Placement {
		m := models[i]
		if ordered {
			// Maximum absolute row sum bounds world-space displacement
			// from any proxy extending beyond the shared prototype.
			for j := range 3 {
				stretch = max(stretch, matrix.Abs(m[j])+matrix.Abs(m[j+4])+matrix.Abs(m[j+8]))
			}
		}
		// The GPU projects an enclosing world-space box. A projective model
		// could cross w=0 between corners, invalidating that enclosure.
		if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
			affine = false
		}
		box := bounds.Transform(m)
		return scene_visibility.Placement{Center: box.Center, Extent: box.Extent}
	})
	if err != nil {
		return nil, err
	}
	s := &StaticInstances{mesh: mesh, models: slices.Clone(models), index: index, minPixels: minPixels, maxPixels: maxPixels, bounds: bounds, affine: affine}
	s.ordered = ordered
	s.shadowStretch = stretch
	if ordered && len(models) >= 4096 {
		if err := s.packStaticSource(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// StaticSection retains the optional range tree independently of a placement
// set. Prepare once before uploading an immutable mesh to also build a
// compact vertex stream for paged directional shadows. New placement sets
// can then share the tree even after the mesh's CPU vertices are released.
type StaticSection struct {
	mesh   *Mesh
	ranges *staticRanges
}

func PrepareStaticSection(mesh *Mesh, ranges bool) StaticSection {
	if mesh != nil && !mesh.dynamic && mesh.virtual == nil && len(mesh.pendingVerts) != 0 {
		mesh.packShadow = true
	}
	template := StaticInstances{mesh: mesh}
	if ranges {
		template.EnableRangeCulling()
	}
	return StaticSection{mesh, template.ranges}
}

// Place shares the immutable spatial index and matrices between sections
// with the same prototype bounds and detail band. Compatible paged sections
// can share a visibility stream while retaining independent draw commands.
func (s StaticSection) Place(field *StaticInstances) *StaticInstances {
	if s.mesh == nil || s.mesh.virtual != nil || s.mesh.dynamic {
		panic("static section requires a fixed, non-virtual mesh")
	}
	v := &StaticInstances{mesh: s.mesh, models: field.models, index: field.index, packed: field.packed,
		bounds: field.bounds, affine: field.affine, minPixels: field.minPixels, maxPixels: field.maxPixels}
	v.pages, v.ordered = field.pages, field.ordered
	v.shadowStretch = field.shadowStretch
	if v.pages == nil && len(v.models) <= 512 {
		v.ranges = s.ranges
	}
	return v
}

// MatchesModels lets a streaming caller retain an unchanged section, including
// its GPU allocations, without exposing the mutable backing slice.
func (s *StaticInstances) MatchesModels(models []matrix.Mat4) bool {
	return slices.Equal(s.models, models)
}

// StaticInstanceStats reports camera draws only. Visible is read from the last
// completed slot and can lag the displayed frame. Shadows have separate cuts.
type StaticInstanceStats struct {
	Placements, Visible, IndirectDraws, DirectDraws, Dispatches int
	// Additional depth-only draw calls issued this frame, counted separately
	// so replay never inflates the visibility, geometry or shading totals.
	MaskedDepthDraws int
	// Color draw calls in ordered runs and using the specialized shader.
	// A single draw can contribute to both.
	MaskedOrderedDraws, MaskedReorderedDraws, MaskedSpecializedDraws int
	// Selected triangle lists after instance and range culling, before
	// backface, clipping and depth tests. MaskedTriangles counts PBR cutouts.
	Triangles, MaskedTriangles, MaskedInstances int
	// InstanceBytes is the visible compacted stream size, excluding any
	// material bound once per draw. A shared stream of model references
	// contributes once. It follows the same slot as Visible.
	InstanceBytes int
	// Occluded counts sections passing frustum and LOD tests but hidden
	// by the depth pyramid, from the same slot as Visible.
	Occluded int
	// Current-frame decisions, independent of the delayed visibility counts.
	// A probe is also counted as a split.
	DepthSplits, DepthBypasses, DepthProbes int
	// Subranges counts indirect commands for large rigid meshes. The
	// broad-phase Visible count still includes fully clipped sections.
	Subranges, ClippedTriangles int
}

type staticInstanceView struct {
	shadowTail [2]uint32 // bitwise light index and optional opacity for multi-draw compatibility
	paged      bool
	split      bool
	stride     int // original padded instance stride in words, including material
	chunks     []staticInstanceChunk
	cpu        *scene_visibility.View
	other      *scene_visibility.View
	order      *maskedFieldDepth
}

type staticInstanceKey struct {
	casterFrusta
	hull       shadowHull
	detail     scene_visibility.DetailBand
	depth      staticDepthPush
	indexCount uint32
	direct     bool
	ranged     bool
	late       bool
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
