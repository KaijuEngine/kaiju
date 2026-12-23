// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/gpu_types"
)

type surfaceSlot struct {
	block    *geometryBlock
	revision uint64
}

const surfaceCacheLimit = 20_000_000

// Retain CPU transport only. A returning scene gets fresh GPU allocations
// and is published again even if its visible lights are unchanged.
type surfaceSolution struct {
	faces  []incident.Triangle
	donors []surfaceDonor
	field  *incident.Field
}

func (r *surfaceSolution) matches(faces []incident.Triangle, donors []surfaceDonor) bool {
	return r != nil && slices.Equal(r.faces, faces) && slices.Equal(r.donors, donors)
}
func (r *surfaceSolution) keyBytes() int {
	return int(unsafe.Sizeof(*r)) + cap(r.faces)*int(unsafe.Sizeof(incident.Triangle{})) + cap(r.donors)*int(unsafe.Sizeof(surfaceDonor{}))
}

// Do not retain tiles or meshes of a departed world. Transform changes
// may share the material set, while uploads replace immutable ray images.
func (r *surfaceSolution) sameMaterials(next []surfaceDonor) bool {
	if r == nil || len(r.donors) != len(next) {
		return false
	}
	for i, d := range r.donors {
		if d.material != next[i].material {
			return false
		}
	}
	return true
}

type surfaceGPU struct {
	current, previous *surfaceSolution
	settings          SurfaceGISettings
	scene             *surfaceSnapshotGI
	field             *incident.Field
	atlas             surfaceAtlas
	lattice           surfaceLattice
	slots             [maxFramesInFlight]surfaceSlot
	revision          uint64
	ready             bool
	failure           error
	stats             SurfaceGIStats
}

func (g *GPUDevice) releaseSurfaceGI(state *globalUniformBufferSet, deferred bool) {
	if state.surface == nil {
		return
	}
	release := func(b *geometryBlock) {
		if b != nil {
			if deferred {
				g.LogicalDevice.retireGeometryBlock(b)
			} else {
				b.destroy(g)
			}
		}
	}
	release(state.surface.lattice.block)
	for _, slot := range state.surface.slots {
		release(slot.block)
	}
	state.surface = nil
	g.invalidateDescriptorCache()
}

func (s *surfaceGPU) build() error { return s.rebuild(nil, nil) }

func (s *surfaceGPU) rebuild(previous, returning *surfaceSolution) error {
	if s.settings.Mode > SurfaceGIIndirect || s.scene == nil {
		return errors.New("invalid surface GI capture")
	}
	s.stats.Skipped = s.scene.skipped
	faces, donors, err := s.scene.triangles()
	if err != nil {
		return err
	}
	s.stats.Faces = len(faces)
	n := s.settings.Subdivisions
	if s.settings.AreaSampling && !s.settings.Adaptive {
		return errors.New("surface GI area sampling requires adaptive levels")
	}
	if s.settings.Adaptive {
		if !s.settings.VertexLattice || (!s.settings.AreaSampling && s.settings.Directions != 32) {
			return errors.New("adaptive surface GI requires the vertex lattice and 32 directions for cosine sampling")
		}
		s.lattice.levels, err = incident.AdaptiveLevels(faces)
		if err != nil {
			return err
		}
		s.stats.CPUBytes += cap(s.lattice.levels)
	}
	for _, o := range s.scene.objects {
		s.stats.CPUBytes += len(o.mesh.corners) * int(unsafe.Sizeof(surfaceCorner{}))
	}
	var atlas surfaceAtlas
	if s.settings.VertexLattice {
		atlas, err = s.latticeAtlas()
	} else {
		atlas, err = buildSurfaceAtlas(faces, n)
	}
	if err != nil {
		return err
	}
	sample := func(face int, u, v matrix.Float) matrix.Vec3 {
		return donors[face].reflectance(u, v)
	}
	var field *incident.Field
	if (s.settings.RefinedSampling || s.settings.CompactDonors) && !s.settings.AreaSampling {
		return errors.New("surface GI refinement and compact donors require area sampling")
	}
	orders := s.settings.Orders
	if orders < 0 || orders > 16 || orders != 0 && (!s.settings.CompactDonors || !s.settings.RefinedSampling) ||
		s.settings.GuideOpenings && orders == 0 || s.settings.TemporalPropagation && (orders < 2 || s.settings.Mode == SurfaceGILookup) {
		return errors.New("invalid surface GI propagation settings")
	}
	s.stats.Orders = max(1, orders)
	if s.settings.CompactDonors {
		if s.settings.AuditDonors {
			return errors.New("surface GI compact donors cannot audit exact hits")
		}
		if orders != 0 && returning.matches(faces, donors) {
			field = returning.field
			s.stats.Restored = true
		} else if orders == 0 {
			field, err = incident.NewCompactLevels(faces, s.lattice.levels, s.settings.Directions, sample, s.settings.DonorCell, s.settings.RefinedSampling)
		} else {
			var emit func(int, matrix.Float, matrix.Float) matrix.Vec3
			for i := range donors {
				if donors[i].material.emission != nil {
					emit = func(face int, u, v matrix.Float) matrix.Vec3 { return donors[face].emitted(u, v) }
					break
				}
			}
			field, err = incident.NewEmissivePropagation(faces, s.lattice.levels, s.settings.Directions, sample, s.settings.DonorCell, orders, s.settings.GuideOpenings, emit)
		}
	} else if s.settings.RefinedSampling {
		field, err = incident.NewRefinedLevels(faces, s.lattice.levels, s.settings.Directions, sample)
	} else if s.settings.AreaSampling {
		field, err = incident.NewAreaLevels(faces, s.lattice.levels, s.settings.Directions, sample)
	} else if s.settings.Adaptive {
		field, err = incident.NewSampledLevels(faces, s.lattice.levels, s.settings.Directions, sample)
	} else {
		field, err = incident.NewSampled(faces, n, s.settings.Directions, sample)
	}
	if err != nil {
		return err
	}
	atlas.words[0] = uint32(s.settings.Mode)
	if cell := s.settings.DonorCell; cell != 0 && !s.settings.CompactDonors {
		if err := field.ShareDonors(cell); err != nil {
			return err
		}
	}
	s.stats.Donors = field.Donors()
	s.atlas, s.field = atlas, field
	s.stats.CPUBytes += field.Bytes() + len(atlas.words)*4
	s.stats.Sites = (len(atlas.words) - atlas.samples) / 3
	if orders != 0 && s.settings.Mode != SurfaceGILookup {
		s.current = &surfaceSolution{faces, donors, field}
		s.stats.CPUBytes += s.current.keyBytes()
		// Reserve room for publication, visibility staging and materials.
		// This ceiling bounds the extra cache, not total process residency.
		if previous.sameMaterials(donors) {
			charge := previous.keyBytes() + previous.field.Bytes()
			if charge+s.stats.CPUBytes <= surfaceCacheLimit {
				s.previous = previous
				s.stats.CPUBytes += charge
			}
		}
	}
	return nil
}

// Spans and the current light slice can grow after the build-time check.
func (s *surfaceGPU) trimPrevious() {
	if s.previous != nil && s.stats.CPUBytes > surfaceCacheLimit {
		s.stats.CPUBytes -= s.previous.keyBytes() + s.previous.field.Bytes()
		s.previous = nil
	}
}

func (s *surfaceGPU) checkLattice() error {
	if s.settings.VertexLattice {
		for _, o := range s.scene.objects {
			if o.mesh.corners == nil {
				return errors.New("surface GI lattice invalidated by vertex update")
			}
		}
	}
	return nil
}

func (s *surfaceGPU) update(lights LightsForRender, clustered bool) error {
	return s.updateSources(lights, clustered, nil, matrix.Vec3{})
}

func (s *surfaceGPU) updateSources(lights LightsForRender, clustered bool, world *SurfaceSources, sun matrix.Vec3) error {
	if err := s.checkLattice(); err != nil {
		return err
	}
	if s.revision != 0 && s.settings.Mode == SurfaceGILookup && (s.settings.Orders == 0 || s.stats.Lights != 0) {
		return nil
	}
	var local SurfaceSources
	if world == nil {
		for i := range lights.Lights {
			local.Add(&lights.Lights[i])
		}
	} else {
		local = *world
		if local.sun > 0 && sun != (matrix.Vec3{}) {
			local.values[local.sun-1].Direction = sun
		}
	}
	if local.failure != "" {
		return errors.New(local.failure)
	}
	count := local.count
	sources := local.values[:count]
	if !clustered {
		for i := range sources {
			sources[i].ClusterRange = 0
		}
	}
	// The field retains its light capacity across blackouts and smaller
	// lists. Only a larger successful solve can allocate a new backing array.
	var before int
	if count > s.stats.Lights {
		before = s.field.Bytes()
	}
	solve := s.field.Update
	if s.settings.TemporalPropagation && !(s.revision == 0 && s.stats.Restored) {
		solve = s.field.Advance
	}
	values, changed, err := solve(sources[:count])
	s.stats.FeedbackAge = s.field.FeedbackAge()
	if err != nil {
		return err
	}
	if count > s.stats.Lights {
		s.stats.CPUBytes += s.field.Bytes() - before
		s.trimPrevious()
	}
	s.stats.Lights = count
	if changed || s.revision == 0 {
		if s.settings.AuditDonors {
			s.stats.RelativeError = s.field.DonorError()
		}
		s.updateLatticeCoverage(values)
		s.atlas.update(values)
		s.revision++
		s.stats.Updates++
	}
	return nil
}

// Slots use the same completed frame fence as the global UBO. No GPU reader
// sees a partial update. A failed update binds the short fallback descriptor.
func (g *GPUDevice) prepareSurfaceGI(state *globalUniformBufferSet, view RenderViewFrame, lights LightsForRender) {
	g.prepareSurfaceBlocks(state, view, lights, newGeometryBlock)
}

type surfaceBlockAllocator func(*GPUDevice, int, gpu_types.BufferUsageFlags) *geometryBlock

func (g *GPUDevice) prepareSurfaceBlocks(state *globalUniformBufferSet, view RenderViewFrame, lights LightsForRender, allocate surfaceBlockAllocator) {
	v := view.Key()
	settings := view.Options.surfaceGI
	var stats SurfaceGIStats
	if v != nil {
		defer func() { v.publishSurfaceGIStats(&view.Options, stats) }()
	}
	s := state.surface
	var previous, returning *surfaceSolution
	if s != nil && s.ready && s.settings == settings && s.scene != view.surface {
		previous, returning = s.current, s.previous
	}
	if s != nil && (s.scene != view.surface || s.settings != settings || settings.Mode == SurfaceGIOff || view.Options.UIIsolation) {
		g.releaseSurfaceGI(state, true)
		s = nil
	}
	if settings.Mode == SurfaceGIOff || view.Options.UIIsolation {
		return
	}
	// A pending hardware diffuse pass owns this view's indirect light.
	// Do not combine two independent solutions. Reflection-only and
	// shadow-only passes may still accompany surface illumination.
	if r := g.rays; r != nil && r.pending && !r.failed && r.view == v && r.settings.GlobalIllumination {
		if s != nil {
			g.releaseSurfaceGI(state, true)
		}
		stats.Fallback = "hardware ray GI selected for this view"
		return
	}
	uploaded := 0
	if s == nil {
		s = &surfaceGPU{settings: settings, scene: view.surface}
		state.surface = s
		s.failure = s.rebuild(previous, returning)
	}
	s.ready = false
	stats = s.stats
	if s.failure != nil {
		stats.Fallback = s.failure.Error()
		return
	}
	if settings.VertexLattice && s.lattice.block == nil {
		// A transient allocation failure must not poison a valid CPU build.
		// Reject invalidated corners before a delayed upload reads them.
		if err := s.checkLattice(); err != nil {
			stats.Fallback = err.Error()
			return
		}
		if err := s.uploadLattice(g, allocate); err != nil {
			// uploadLattice prepares spans before requesting the buffer.
			// Roll those back so repeated failures cannot grow the ledger.
			for _, draw := range s.lattice.draws {
				draw.spans = nil
			}
			s.stats.CPUBytes = stats.CPUBytes
			stats.Fallback = err.Error()
			return
		}
		s.trimPrevious()
		uploaded = s.stats.GPUBytes
		stats = s.stats
		stats.UploadedBytes = uploaded
	}
	if err := s.updateSources(lights, view.Options.clusteredLighting(), view.surfaceSources, state.lights.sunOverride); err != nil {
		stats.Fallback = err.Error()
		return
	}
	stats = s.stats
	stats.UploadedBytes = uploaded
	slot := &s.slots[g.Painter.currentFrame]
	if slot.block == nil {
		slot.block = allocate(g, 4*len(s.atlas.words), gpu_types.BufferUsageStorageBufferBit)
		if slot.block == nil {
			stats.Fallback = "surface GI buffer allocation failed"
			return
		}
		// Keep earlier frame slots charged on subsequent fallback frames.
		s.stats.GPUBytes += slot.block.capacity
		stats.GPUBytes = s.stats.GPUBytes
	}
	if slot.revision != s.revision {
		start := 0
		if slot.revision != 0 {
			start = s.atlas.samples
		}
		dst := unsafe.Slice((*uint32)(unsafe.Pointer(&slot.block.mapped[0])), len(s.atlas.words))
		stats.UploadedBytes += 4 * copy(dst[start:], s.atlas.words[start:])
		slot.revision = s.revision
	}
	s.ready = true
	// View uniforms are populated again before each frame. Suppress
	// screen-space diffuse only on successful publication. Leave the
	// radius, AO and contact shadows unchanged on every path.
	if u := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame]); u != nil {
		u.SceneIndirect[2] = 0
	}
}
