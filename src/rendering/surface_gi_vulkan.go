// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/gpu_types"
)

type surfaceSlot struct {
	block    *geometryBlock
	revision uint64
}

type surfaceGPU struct {
	settings SurfaceGISettings
	scene    *surfaceSnapshotGI
	field    *incident.Field
	atlas    surfaceAtlas
	lattice  surfaceLattice
	slots    [maxFramesInFlight]surfaceSlot
	revision uint64
	ready    bool
	failure  error
	stats    SurfaceGIStats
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

func (s *surfaceGPU) build() error {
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
	if s.settings.AreaSampling {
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
	if cell := s.settings.DonorCell; cell != 0 {
		if err := field.ShareDonors(cell); err != nil {
			return err
		}
		s.stats.Donors = field.Donors()
	}
	s.atlas, s.field = atlas, field
	s.stats.CPUBytes += field.Bytes() + len(atlas.words)*4
	s.stats.Sites = (len(atlas.words) - atlas.samples) / 3
	return nil
}

func (s *surfaceGPU) update(lights LightsForRender, clustered bool) error {
	if s.settings.VertexLattice {
		for _, o := range s.scene.objects {
			if o.mesh.corners == nil {
				return errors.New("surface GI lattice invalidated by vertex update")
			}
		}
	}
	if s.revision != 0 && s.settings.Mode == SurfaceGILookup {
		return nil
	}
	var points [MaxLocalLights]incident.Point
	count := 0
	for i := range lights.Lights {
		l := &lights.Lights[i]
		if !l.IsValid() || l.lightType != LightTypePoint || l.intensity <= 0 {
			continue
		}
		if count == len(points) {
			return errors.New("surface GI point light capacity exceeded")
		}
		p := incident.Point{Position: l.position, Radiance: l.diffuse.Scale(matrix.Float(l.intensity)),
			Constant: matrix.Float(l.constant), Linear: matrix.Float(l.linear), Quadratic: matrix.Float(l.quadratic)}
		if clustered {
			p.ClusterRange = matrix.Float(l.clusterRange)
		}
		points[count] = p
		count++
	}
	s.stats.Lights = count
	values, changed, err := s.field.Update(points[:count])
	if err != nil {
		return err
	}
	if changed {
		if s.settings.AuditDonors {
			s.stats.RelativeError = s.field.DonorError()
		}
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
		defer func() { v.mutex.Lock(); v.surfaceStats = stats; v.mutex.Unlock() }()
	}
	s := state.surface
	if s != nil && (s.scene != view.surface || s.settings != settings || settings.Mode == SurfaceGIOff || view.Options.UIIsolation) {
		g.releaseSurfaceGI(state, true)
		s = nil
	}
	if settings.Mode == SurfaceGIOff || view.Options.UIIsolation {
		return
	}
	uploaded := 0
	if s == nil {
		s = &surfaceGPU{settings: settings, scene: view.surface}
		state.surface = s
		s.failure = s.build()
		if s.failure == nil && settings.VertexLattice {
			s.failure = s.uploadLattice(g, allocate)
			uploaded = s.stats.GPUBytes
		}
	}
	s.ready = false
	stats = s.stats
	stats.UploadedBytes = uploaded
	if s.failure != nil {
		stats.Fallback = s.failure.Error()
		return
	}
	if err := s.update(lights, view.Options.clusteredLighting()); err != nil {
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
	for _, slot := range s.slots {
		if slot.block != nil {
			stats.GPUBytes += slot.block.capacity
		}
	}
	s.ready = true
}
