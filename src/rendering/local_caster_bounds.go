// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import "kaijuengine.com/engine/geometry"

// Cache one union per captured stream. Point lights can test six faces per
// frame and every face sees the same immutable model records.
type localCasterBounds struct {
	box          geometry.AABB
	revision     uint64
	meshRevision uint32
	valid        bool
	regions      *localShadowRegions
}

// A diagonal cascade scroll draws two disjoint strips. Missing the first
// strip is insufficient to reject a caster from the whole pass.
func (s *DrawInstanceViewState) directionalShadowVisible(group *DrawInstanceGroup, lights *casterFrusta) bool {
	return !s.frameData.ready || s.localShadowVisible(group, lights.frustum) ||
		(lights.twoStrips && s.localShadowVisible(group, lights.otherFrustum()))
}

func (s *DrawInstanceViewState) localShadowVisible(group *DrawInstanceGroup, frustum geometry.Frustum) bool {
	f := &s.frameData
	if f.visibleCount <= 0 {
		return false
	}
	// The static selector handles placement fields. Deformed meshes,
	// custom projection and missing bounds must remain conservative.
	if group.static != nil || group.Mesh == nil || group.Mesh.dynamic || len(f.bound) != 0 ||
		group.MaterialInstance == nil || !group.MaterialInstance.Shader.clipsShadowDepth() ||
		group.instanceSize < int(ShaderBaseDataSize) || f.visibleCount > len(f.raw)/group.instanceSize {
		return true
	}
	cache := &s.localBounds
	if !cache.valid || cache.revision != f.revision || cache.meshRevision != group.Mesh.geometryRevision {
		// A single mesh can repeat across several rooms. Keep the union
		// for fast rejection, then test separated clusters before submitting
		// the entire group to a light between them.
		volume := shadowDamage{split: f.visibleCount <= 128, regions: cache.regions}
		if volume.regions != nil {
			volume.regions.count = 0
		}
		for i := range f.visibleCount {
			if !volume.include(group.Mesh.bounds, f.raw[i*group.instanceSize:]) {
				cache.valid = false
				return true
			}
		}
		*cache = localCasterBounds{box: volume.bounds, revision: f.revision, meshRevision: group.Mesh.geometryRevision, valid: true, regions: volume.regions}
	}
	if !cache.box.IntersectsFrustum(frustum) {
		return false
	}
	if r := cache.regions; r != nil && r.count > 0 {
		for i := range r.count {
			if r.boxes[i].IntersectsFrustum(frustum) {
				return true
			}
		}
		return false
	}
	return true
}
