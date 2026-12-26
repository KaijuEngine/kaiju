// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"unsafe"
	"weak"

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
	patches           *patchPass
	transfer          *surfaceTransfer
	visible           *surfaceVisible
	current, previous *surfaceSolution
	chartTexture      *TextureId
	chart             *chartGPU
	reference         *SurfaceSources
	settings          SurfaceGISettings
	scene             *surfaceSnapshotGI
	field             *incident.Field
	atlas             surfaceAtlas
	lattice           surfaceLattice
	corners           []weak.Pointer[surfaceCorner]
	slots             [maxFramesInFlight]surfaceSlot
	revision          uint64
	imageRevision     uint64
	ready             bool
	failure           error
	stats             SurfaceGIStats
}

func (g *GPUDevice) releaseSurfaceGI(state *globalUniformBufferSet, deferred bool) {
	g.replaceSurfaceGI(state, nil, deferred)
}

func (g *GPUDevice) replaceSurfaceGI(state *globalUniformBufferSet, next *surfaceGPU, deferred bool) {
	old := state.surface
	state.surface = next
	if old == nil {
		return
	}
	var keep *geometryBlock
	if next != nil {
		keep = next.lattice.block
	}
	if surfacePeakEnabled {
		surfacePeakRelease(state, deferred, keep)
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
	if old.visible != nil {
		if deferred {
			g.afterGraphicsReaders(func() { old.visible.destroy(g) })
		} else {
			old.visible.destroy(g)
		}
	}
	if old.transfer != nil {
		old.transfer.destroy(g, deferred)
	}
	if p := old.patches; p != nil {
		release(p.previous)
		destroy := func() {
			if p.queries != nil {
				p.queries.release(g)
			}
			p.kernel.release(g)
		}
		if deferred {
			g.afterGraphicsReaders(destroy)
		} else {
			destroy()
		}
	}
	if old.lattice.block != keep {
		release(old.lattice.block)
	}
	old.lattice.block = nil
	if c := old.chart; c != nil {
		release(c.addresses)
		for _, b := range c.meshes {
			release(b)
		}
		g.releaseChartTexture(old.chartTexture, deferred)
	}
	for _, slot := range old.slots {
		release(slot.block)
	}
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
	if s.settings.VertexLattice {
		// A full mesh replacement changes skySurface. Also distinguish
		// corner captures on the same mesh without keeping old arrays alive.
		s.corners = make([]weak.Pointer[surfaceCorner], len(s.scene.objects))
		for i, o := range s.scene.objects {
			if len(o.mesh.corners) == 0 {
				return errors.New("surface GI lattice missing corner capture")
			}
			s.corners[i] = weak.Make(&o.mesh.corners[0])
		}
		s.stats.CPUBytes += cap(s.corners) * int(unsafe.Sizeof(s.corners[0]))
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
		for i, o := range s.scene.objects {
			if len(o.mesh.corners) == 0 || i >= len(s.corners) || s.corners[i].Value() != &o.mesh.corners[0] {
				return errors.New("surface GI lattice invalidated by vertex update")
			}
		}
	}
	return nil
}

// Only local vertex attributes and the exact ordered tessellation enter the
// immutable geometry block. Never touch its contents while earlier frames
// may still reference them. The field, slots and draw coverage are separate.
func (s *surfaceGPU) reuseLattice(old *surfaceGPU) {
	if s.failure != nil || !s.settings.VertexLattice || !old.ready || s.settings != old.settings ||
		old.lattice.block == nil || !old.lattice.block.buffer.IsValid() || !old.lattice.block.memory.IsValid() ||
		s.stats.Sites != old.stats.Sites || s.stats.Faces != old.stats.Faces ||
		s.lattice.indices != old.lattice.indices || !slices.Equal(s.lattice.levels, old.lattice.levels) ||
		len(s.scene.objects) != len(old.scene.objects) || !slices.Equal(s.corners, old.corners) {
		return
	}
	for i, o := range s.scene.objects {
		prior := old.scene.objects[i]
		a, b := s.lattice.draws[o.mesh], old.lattice.draws[o.mesh]
		if o.mesh != prior.mesh || o.material != prior.material || o.model.ExtractScale() != prior.model.ExtractScale() ||
			a == nil || b == nil || b.block != old.lattice.block || a.first != b.first || a.count != b.count ||
			a.begin != b.begin || a.end != b.end || a.face != b.face {
			return
		}
	}
	s.lattice.block = old.lattice.block
	s.stats.GPUBytes += s.lattice.block.capacity
	for mesh, draw := range s.lattice.draws {
		prev := old.lattice.draws[mesh]
		draw.block = s.lattice.block
		prev.block = nil
		if prev.spans != nil {
			draw.spans = make([]surfaceSpan, 0, cap(prev.spans))
			s.stats.CPUBytes += cap(draw.spans) * int(unsafe.Sizeof(surfaceSpan{}))
		}
	}
	s.trimPrevious()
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
	local := gatherSurfaceSources(lights, clustered, world, sun)
	if local.failure != "" {
		return errors.New(local.failure)
	}
	count := local.count
	sources := local.values[:count]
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
	if surfacePeakEnabled {
		g.measureSurfacePeak(state, view, lights)
		return
	}
	g.prepareSurfaceBlocks(state, view, lights, surfaceAllocator(view.Options.surfaceGI))
}

// The chart vertex/index and address streams are read on every draw.
// Only the small per-frame instance headers change. Prefer a CPU mapping
// of device-local memory so the graphics queue can reuse the static bytes
// without fetching them over the host bus on every frame.
func surfaceAllocator(settings SurfaceGISettings) surfaceBlockAllocator {
	if settings.ChartCheck.tileInput() {
		return newTileBlock
	}
	if settings.ChartCheck != SurfaceChartOff {
		return newChartBlock
	}
	return newGeometryBlock
}

// Tile incident draws validate the fenced instance headers against the
// canonical row on the CPU. On discrete GPUs reads through a device-local
// mapping can cross the host bus once per word. Only the address stream
// needs a CPU-readable cache. Keep the existing preference for mesh data
// and upload slots, and the same coherent fallback on every device.
func newTileBlock(g *GPUDevice, n int, usage gpu_types.BufferUsageFlags) *geometryBlock {
	const flags = gpu_types.MemoryPropertyHostVisibleBit | gpu_types.MemoryPropertyHostCoherentBit | gpu_types.MemoryPropertyHostCachedBit
	if usage == gpu_types.BufferUsageStorageBufferBit && g.PhysicalDevice.FindMemoryType(^uint32(0), flags) >= 0 {
		if block := allocateGeometryBlock(g, n, usage, flags); block != nil {
			if os.Getenv("KAIJU_TEST_VULKAN") == "1" {
				fmt.Fprintf(os.Stderr, "KAIJU_CHART_ALLOCATION cached=true bytes=%d usage=%d\n", n, usage)
			}
			return block
		}
	}
	return newChartBlock(g, n, usage)
}

func newChartBlock(g *GPUDevice, n int, usage gpu_types.BufferUsageFlags) *geometryBlock {
	const flags = gpu_types.MemoryPropertyHostVisibleBit | gpu_types.MemoryPropertyHostCoherentBit | gpu_types.MemoryPropertyDeviceLocalBit
	if g.PhysicalDevice.FindMemoryType(^uint32(0), flags) >= 0 {
		if block := allocateGeometryBlock(g, n, usage, flags); block != nil {
			if os.Getenv("KAIJU_TEST_VULKAN") == "1" {
				fmt.Fprintf(os.Stderr, "KAIJU_CHART_ALLOCATION local=true bytes=%d usage=%d\n", n, usage)
			}
			return block
		}
	}
	return newGeometryBlock(g, n, usage)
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
	if settings.Mode == SurfaceGIOff || view.Options.UIIsolation {
		g.releaseSurfaceGI(state, true)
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
	// An image-only write can follow capture without changing any scene
	// pointer. Check before reusing either the active or returning solution.
	revision := g.LogicalDevice.surfaceImages.revision.Load()
	if revision != 0 && (s == nil || s.scene != view.surface || s.imageRevision != revision) && view.surface.staleDonor() {
		g.releaseSurfaceGI(state, true)
		stats.Fallback = "surface GI donor changed outside the texture upload path"
		return
	}
	if settings.PatchSize != 0 {
		sources := gatherSurfaceSources(lights, view.Options.clusteredLighting(), view.surfaceSources, state.lights.sunOverride)
		stats = g.preparePatches(state, view, sources)
		return
	}
	if settings.ChartCheck.usesVisible() {
		sources := gatherSurfaceSources(lights, view.Options.clusteredLighting(), view.surfaceSources, state.lights.sunOverride)
		stats = g.prepareVisible(state, view, sources)
		return
	}
	uploaded := 0
	if settings.ChartCheck != SurfaceChartOff {
		var reference *SurfaceSources
		if settings.ChartCheck == SurfaceChartReference {
			src := gatherSurfaceSources(lights, view.Options.clusteredLighting(), view.surfaceSources, state.lights.sunOverride)
			if src.failure != "" {
				g.releaseSurfaceGI(state, true)
				stats.Fallback = src.failure
				return
			}
			reference = &src
		}
		if s == nil || s.scene != view.surface || s.settings != settings {
			s = &surfaceGPU{scene: view.surface, settings: settings, reference: reference}
			s.failure = s.prepareChartData(g, allocate)
			g.replaceSurfaceGI(state, s, true)
			uploaded = s.stats.UploadedBytes
		} else if reference != nil && (s.reference == nil || *s.reference != *reference) {
			s.ready = false
			stats.Fallback = "frozen chart reference requires unchanged lights"
			return
		}
		stats = s.stats
		stats.UploadedBytes = uploaded
		if s.failure == nil && settings.ChartCheck.usesTransfer() {
			s.ready = false
			src := gatherSurfaceSources(lights, view.Options.clusteredLighting(), view.surfaceSources, state.lights.sunOverride)
			// This is a per-view condition, including on otherwise reusable
			// frames. Keep the field for a safe return but reject publication,
			// stationary reuse and draw bindings while the guard fails.
			if settings.ChartCheck.guardedPieces() && !s.transfer.exteriorSafe((*GlobalShaderData)(state.mapped[g.Painter.currentFrame]), &src) {
				stats.Fallback = "exposed surface requires an exterior camera, near plane and point source"
				return
			}
			s.failure = s.updateTransfer(g, src, allocate, &stats, (*GlobalShaderData)(state.mapped[g.Painter.currentFrame]))
			s.imageRevision = revision
		}
		if s.failure != nil {
			stats.Fallback = s.failure.Error()
			g.releaseSurfaceGI(state, true)
			return
		}
		s.ready = true
		if settings.ChartCheck.usesTransfer() && (settings.Mode == SurfaceGILive || settings.Mode == SurfaceGIIndirect) {
			// The live first bounce replaces screen-space diffuse. Keep
			// ordinary lighting intact for zero, markers and failed builds.
			g.publishSurfaceLighting(state, settings.Mode)
		}
		return
	}
	if s == nil || s.scene != view.surface || s.settings != settings {
		old := s
		var previous, returning *surfaceSolution
		if old != nil && old.ready && old.settings == settings {
			previous, returning = old.current, old.previous
		}
		s = &surfaceGPU{settings: settings, scene: view.surface}
		s.failure = s.rebuild(previous, returning)
		if old != nil {
			s.reuseLattice(old)
		}
		g.replaceSurfaceGI(state, s, true)
	}
	s.imageRevision = revision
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
	g.publishSurfaceLighting(state, settings.Mode)
}

func (g *GPUDevice) publishSurfaceLighting(state *globalUniformBufferSet, mode SurfaceGIMode) {
	// View uniforms are populated again before each frame. Suppress
	// screen-space diffuse only on successful publication. Leave the
	// radius, AO and contact shadows unchanged on every path.
	if u := (*GlobalShaderData)(state.mapped[g.Painter.currentFrame]); u != nil {
		u.SceneIndirect[2] = 0
		// Fog and shafts are composited after material evaluation. Their
		// in-scattering would show up as bounced light even at blackout.
		// Only change this frame's successful diagnostic publication.
		if mode == SurfaceGIIndirect {
			// Ordinary screen-space bounce gain is nonnegative. Reserve
			// the negative value for empty-pixel handling in sceneRadiance.
			// Keep the original sky inputs for occupied pixel arithmetic.
			u.SceneIndirect[2] = -1
			u.SceneSun[3] = 0
			u.Atmosphere.Fog[0] = 0
			u.Atmosphere.Controls[2] = 0
			u.Atmosphere.Controls[0] = 0
			state.request.shafts = false
		}
	}
}
