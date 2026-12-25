//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/charts"
	"kaijuengine.com/rendering/gi/firsthit"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A single queue serializes producer and consumer. Only fenced per-frame
// draw headers are host-written after initialization. Other dynamic data
// is embedded in the command stream.
type surfaceVisible struct {
	fresh           *freshGeometry
	cache           *cacheDirectory
	field           *firsthit.Visible
	block, feedback *geometryBlock
	pending         [maxFramesInFlight]bool
	owner           surfaceOwnership
	requests        *firsthit.Requests
	raster          surfaceRequests
	kernels         [4]chartPublisher
	ids             map[chartPlacementKey]uint32
	pass            *RenderPass
	meshes          []*skySurface
	order           []uint32
	failed          string
}

func (s *surfaceVisible) destroy(g *GPUDevice) {
	if s.cache != nil {
		for _, b := range s.cache.meshes {
			b.destroy(g)
		}
	}
	for i := range s.kernels {
		s.kernels[i].release(g)
	}
	if s.fresh != nil {
		s.fresh.release(g)
	}
	s.raster.destroy(g)
	s.owner.destroy(g)
	if s.block != nil {
		s.block.destroy(g)
	}
	if s.feedback != nil {
		s.feedback.destroy(g)
	}
	*s = surfaceVisible{}
}

func (s *surfaceVisible) coverage() *surfaceOwnership {
	if s.requests != nil || s.cache != nil {
		return &s.raster.surfaceOwnership
	}
	return &s.owner
}

func (s *surfaceVisible) validExtent(ext vk.Extent2D) bool {
	if s.pass == nil || len(s.pass.construction.AttachmentDescriptions) != 4 {
		return false
	}
	format := s.pass.construction.AttachmentDescriptions[3].Format
	if s.cache != nil {
		ext.Width = (ext.Width + 3) / 4
		ext.Height = (ext.Height + 3) / 4
	}
	if s.requests != nil || s.cache != nil {
		format = opaqueStencilFormat(format)
	}
	o := s.coverage()
	return o.extent == ext && o.depth.Format == format
}

func (s *surfaceVisible) binding(state *DrawInstanceViewState, m *skySurface, frame int) (gpu_types.Buffer, int, int) {
	off := 4 * s.field.Display
	if s.cache != nil {
		d, at, ok := s.cache.bind(s.block, state, m, frame)
		if !ok {
			return gpu_types.Buffer{}, 0, 0
		}
		state.chart = d
		off = at
	}
	return s.block.buffer, off, s.block.capacity - off
}

func (g *GPUDevice) prepareVisible(state *globalUniformBufferSet, view RenderViewFrame, src SurfaceSources) SurfaceGIStats {
	settings := view.Options.surfaceGI
	fail := func(reason string) SurfaceGIStats {
		g.releaseSurfaceGI(state, true)
		return SurfaceGIStats{Fallback: reason}
	}
	if src.failure != "" {
		return fail(src.failure)
	}
	if view.surface == nil || view.surface.staleDonor() || view.Target() != nil || settings.VertexLattice || (settings.Mode != SurfaceGILive && settings.Mode != SurfaceGILookup) ||
		view.Options.TemporalAA || g.stationary.enabled || view.pointFace != 0 || g.Painter.caches == nil ||
		state.temporal != nil && state.temporal.active {
		return fail("visible receivers need current opaque geometry and a single native perspective view")
	}
	w, h := int(g.LogicalDevice.SwapChain.Extent.Width()), int(g.LogicalDevice.SwapChain.Extent.Height())
	s := state.surface
	if s == nil || s.scene != view.surface || s.settings != settings || s.visible == nil ||
		s.visible.pass != g.LogicalDevice.renderPassCache["opaque"] || !s.visible.validExtent(vk.Extent2D{Width: uint32(w), Height: uint32(h)}) {
		next := &surfaceGPU{settings: settings, scene: view.surface, visible: &surfaceVisible{}}
		if err := next.prepareSites(g, w, h); err != nil {
			next.visible.destroy(g)
			return fail(err.Error())
		}
		g.replaceSurfaceGI(state, next, true)
		s = next
	}
	v := s.visible
	idx := g.Painter.currentFrame
	if v.pending[idx] {
		row := unsafe.Slice((*uint32)(unsafe.Pointer(&v.feedback.mapped[64*idx])), 16)
		s.stats.SiteCount, s.stats.SiteFailure = row[6], row[14]
		if v.cache != nil {
			s.stats.CacheRejected = row[13]
		}
		v.pending[idx] = false
		if row[14] != 0 || row[6] > firsthit.MaxQueries {
			s.failure = errors.New("visible receiver allocation, reconstruction or traversal failed")
		}
	}
	s.ready = false
	if s.failure != nil {
		s.stats.Fallback = s.failure.Error()
		return s.stats
	}
	if state.mapped[idx] == nil || src.count < 0 || src.count > len(src.values) {
		return fail("missing camera or invalid source count")
	}
	u := (*GlobalShaderData)(state.mapped[idx])
	if v.fresh != nil && (src.count > 1 || src.count == 1 && src.values[0].Kind != incident.PointSource) {
		return fail("interleaved receiver requires a single point source")
	}
	if err := v.field.Update(u.View, u.Projection, src.values[:src.count], settings.Directions); err != nil {
		return fail(err.Error())
	}
	s.ready = true
	s.stats.Lights = src.count
	s.stats.Updates++
	s.stats.Fallback = ""
	s.stats.UploadedBytes = 4 * (len(v.field.Header) + len(v.field.Camera) + 4)
	if v.cache != nil {
		// One enable word instead of the four-word screen descriptor.
		s.stats.UploadedBytes -= 12
		v.cache.drawBytes.Store(0)
	}
	if s.stats.Updates == 1 {
		if v.fresh != nil {
			s.stats.UploadedBytes += 36*s.stats.Faces + int(rayInstanceSize)
		}
		if v.cache != nil {
			for _, b := range v.cache.meshes {
				s.stats.UploadedBytes += b.capacity
			}
		}
		s.stats.UploadedBytes += 4*v.field.Owners + v.coverage().input.capacity
		if settings.Mode == SurfaceGILookup && v.fresh == nil {
			s.stats.UploadedBytes += 4 * (v.field.Size - v.field.Results)
		}
	}
	return s.stats
}

func (s *surfaceGPU) prepareSites(g *GPUDevice, w, h int) error {
	v := s.visible
	pass := g.LogicalDevice.renderPassCache["opaque"]
	if pass == nil || len(pass.construction.AttachmentDescriptions) != 4 || !g.PhysicalDevice.FindGraphicsFamiliy().IsCompute {
		return errors.New("missing opaque depth or graphics compute support")
	}
	lim := g.PhysicalDevice.Properties.Limits
	if lim.MaxComputeWorkGroupInvocations < 128 || lim.MaxComputeWorkGroupSize[0] < 128 || lim.MaxComputeWorkGroupSize[1] < 8 || lim.MaxComputeWorkGroupCount[0] < firsthit.MaxQueries ||
		lim.MaxComputeSharedMemorySize < 16384 || w < 1 || h < 1 || uint32((h+7)/8) > lim.MaxComputeWorkGroupCount[1] {
		return errors.New("visible compute limits exceeded")
	}
	objects := s.scene.objects
	if len(objects) == 0 || len(objects) > 4096 || s.scene.failure != "" || s.scene.skipped != 0 {
		if s.scene.failure != "" {
			return errors.New(s.scene.failure)
		}
		return errors.New("incomplete visible scene")
	}
	meshes := make([]*skySurface, len(objects))
	v.meshes = meshes
	v.pass = pass
	parts := make([]charts.Placement, len(objects))
	order := make([]ownershipPlacement, len(objects))
	v.ids = make(map[chartPlacementKey]uint32, len(objects))
	v.order = make([]uint32, 0, len(objects))
	var corners []matrix.Vec3
	for i, o := range objects {
		m := o.mesh
		if o.source != nil {
			original := o.source.prepareOriginal(g, o.sourceKey)
			if original == nil {
				return errors.New("missing original visible mesh")
			}
			m = original.sky
		}
		if m == nil || o.chart.group == nil || o.chart.item == nil || len(m.indices) > 3*65536-len(corners) || len(m.indices)%3 != 0 {
			return errors.New("invalid visible placement")
		}
		if _, ok := v.ids[o.chart]; ok {
			return errors.New("duplicate visible placement")
		}
		v.ids[o.chart] = uint32(i)
		order[i] = ownershipPlacement{uint32(len(corners) / 3), uint32(len(m.indices) / 3), o.model}
		meshes[i] = m
		p := make([]matrix.Vec3, len(m.points))
		transform := skyObject{model: o.model}
		for j, q := range m.points {
			p[j] = transform.point(q)
		}
		for _, k := range m.indices {
			if int64(k) >= int64(len(m.points)) {
				return errors.New("invalid original triangle index")
			}
			corners = append(corners, m.points[k])
		}
		parts[i] = charts.Placement{Positions: p, Indices: m.indices}
	}
	faces, materials, err := s.scene.firstHitInputs(meshes)
	if err != nil {
		return err
	}
	l, err := charts.BuildCompact(parts, chartWidth, chartHeight, 4)
	if err != nil {
		return err
	}
	guards, err := charts.PackGuards(parts, l)
	if err != nil {
		return err
	}
	var field *firsthit.Visible
	var prefix []uint32
	align := max(4, int(lim.MinStorageBufferOffsetAlignment))
	if s.settings.ChartCheck.usesCache() {
		return s.prepareCache(g, parts, l, faces, materials, guards, corners, order, w, h, align)
	}
	if s.settings.ChartCheck == SurfaceChartRequests || s.settings.ChartCheck == SurfaceChartFiltered {
		v.requests, prefix, err = firsthit.PrepareRequests(faces, materials, guards, w, h, align)
		if err == nil {
			field = v.requests.Visible
		}
	} else {
		field, prefix, err = firsthit.PrepareVisible(faces, materials, guards, w, h, align)
	}
	if err != nil {
		return err
	}
	if s.settings.ChartCheck == SurfaceChartFiltered {
		if s.settings.Directions < 1 || s.settings.Directions > 64 {
			return errors.New("unsupported packet direction count")
		}
		if err := v.requests.AnchorRequests(faces, prefix); err != nil {
			return err
		}
		mates, err := charts.PlanarMates(parts, l)
		if err != nil {
			return err
		}
		if len(mates) != len(faces) {
			return errors.New("inconsistent planar face table")
		}
		// The first-hit geometry reserves the fourth component of p1.
		// A zero entry never admits a tap from a neighboring face.
		for i, mate := range mates {
			prefix[int(field.Header[2])+12*i+7] = mate
		}
	}
	v.field = field
	if freshOption == "3" && s.settings.ChartCheck == SurfaceChartVisible {
		if !surfaceQueryRequest || ((w+7)/8)*((h+7)/8) > firsthit.MaxQueries {
			return errors.New("unsupported interleaved receiver device or extent")
		}
		v.fresh = new(freshGeometry)
		address, size, err := v.fresh.prepare(g, faces)
		if err != nil {
			return err
		}
		// Camera rows use only xyz. Keep the TLAS and scratch offsets in
		// padding preserved by Visible.Update, including camera cuts.
		field.Camera[7], field.Camera[11] = uint32(address), uint32(address>>32)
		field.Camera[15] = uint32(field.Queries)
		field.Size = field.Queries + 4*w*h
		if s.settings.Mode == SurfaceGILive {
			field.Camera[19] = 1
		}
		s.stats.GPUBytes += size
		s.stats.CPUBytes += int(unsafe.Sizeof(*v.fresh) + unsafe.Sizeof(*v.fresh.frame))
	}
	if field.Size*4 > int(lim.MaxStorageBufferRange) {
		return errors.New("visible scene exceeds storage binding range")
	}
	v.block = newChartBlock(g, 4*field.Size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferDstBit|gpu_types.BufferUsageTransferSrcBit)
	v.feedback = newGeometryBlock(g, 64*maxFramesInFlight, gpu_types.BufferUsageTransferDstBit)
	if v.block == nil || v.feedback == nil {
		return errors.New("visible scene allocation failed")
	}
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&v.block.mapped[0])), field.Size)
	copy(words, prefix)
	if s.settings.Mode == SurfaceGILookup && v.fresh == nil {
		// Mapped-zero control. The static result range is disjoint from
		// every owner, weight and query. All other work runs as usual.
		clear(words[field.Results:])
	}
	db := g.Painter.caches.AssetDatabase()
	vert, err := db.Read("firsthit_owner.vert.spv")
	if err != nil {
		return err
	}
	fragment := "firsthit_owner.frag.spv"
	paths := []string{"firsthit_sites.comp.spv", "firsthit.comp.spv", "firsthit_resolve.comp.spv"}
	if v.requests != nil {
		fragment = "firsthit_request.frag.spv"
		paths[0], paths[2] = "firsthit_assign.comp.spv", "firsthit_publish.comp.spv"
		if s.settings.ChartCheck == SurfaceChartFiltered {
			paths[1], paths[2] = "firsthit_packet.comp.spv", "firsthit_filter.comp.spv"
			if v.requests.EnableSecondary() {
				paths = append(paths, "firsthit_secondary.comp.spv")
			}
		}
	}
	frag, err := db.Read(fragment)
	if err != nil {
		return err
	}
	depth := pass.construction.AttachmentDescriptions[3].Format
	if v.requests != nil {
		err = v.raster.prepare(g, w, h, depth, corners, order, vert, frag, v.block)
	} else {
		err = v.owner.prepare(g, w, h, depth, corners, order, vert, frag)
	}
	if err != nil {
		return err
	}
	if v.fresh != nil {
		paths = nil
		for i, code := range [][]byte{firsthit.InterleaveShader, firsthit.InterleaveResolveShader} {
			p := &v.kernels[i]
			p.shader = newBuiltinComputeShader("firsthit_resolve.comp.spv")
			if err = g.createComputeModule(p.shader, code); err != nil {
				return err
			}
			if err = p.describe(g, v.block); err != nil {
				return err
			}
		}
	}
	for i, path := range paths {
		if err = v.kernels[i].prepare(g, path, v.block); err != nil {
			return err
		}
	}
	s.stats.Faces = len(faces)
	s.stats.Sites = firsthit.MaxQueries
	if s.settings.Mode == SurfaceGILive {
		s.stats.Orders = 1
	}
	s.stats.GPUBytes += v.block.capacity + v.feedback.capacity + int(v.coverage().bytes)
	// Live allocation only. Track construction and retired peaks separately.
	s.stats.CPUBytes += int(unsafe.Sizeof(*v)+unsafe.Sizeof(*field)) + len(objects)*(4+8+int(unsafe.Sizeof(meshes[0]))+int(unsafe.Sizeof(chartPlacementKey{})))
	return nil
}

func hasWorldOwners(groups []DrawInstanceGroup, mask RenderLayerMask) bool {
	for i := range groups {
		g := &groups[i]
		if !g.destroyed && !g.shadowCaster && !g.IsEmpty() && g.EffectiveLayer() != RenderLayerUI && g.MatchesLayer(mask) {
			return true
		}
	}
	return false
}

func (v *surfaceVisible) orderDraws(view RenderViewFrame, mask RenderLayerMask, draws []ShaderDraw, mats []*Material, active []bool) {
	v.order = v.order[:0]
	v.failed = "unsupported opaque owner stream"
	for i, d := range draws {
		// Camera culling affects ownership, never donor visibility. An
		// off-screen displaced mesh would invalidate world intersections.
		if !active[i] && !hasWorldOwners(d.instanceGroups, mask) {
			continue
		}
		m := mats[i]
		if view.ViewMode() != RenderViewModeNormal || view.Options.viewportDisplay() != nil || !ownershipEligible(v.pass, m) || d.pushConstantData != nil || v.cache != nil && !m.Shader.RenderId.cacheCompatible {
			return
		}
		if !active[i] {
			continue
		}
		for j := range d.instanceGroups {
			group := &d.instanceGroups[j]
			if !group.MatchesLayer(mask) {
				continue
			}
			state := group.viewStates[view.Key()]
			if state == nil || group.Mesh == nil || group.destroyed || !group.IsReady() || group.static != nil || state.static != nil || group.spriteBatch || group.spriteSurface != nil || group.gpuSprites || state.litSurface != nil || state.geometry.debug || len(state.geometry.ranges) != 0 || len(state.geometry.indirect) != 0 {
				return
			}
			if state.visibleCount == 0 || state.geometry.culled {
				continue
			}
			if len(state.visible) != state.visibleCount {
				return
			}
			if v.cache != nil && (state.chart == nil || state.chart != v.cache.draws[state]) {
				v.failed = "unbound surface cache placement"
				return
			}
			for _, item := range state.visible {
				if item == nil {
					return
				}
				id, ok := v.ids[chartPlacementKey{state, item.Base()}]
				if !ok || len(v.order) == cap(v.order) {
					return
				}
				mesh := group.Mesh.sky
				if state.geometry.original != nil {
					mesh = state.geometry.original.sky
				}
				if mesh != v.meshes[id] {
					v.failed = "visible mesh differs from captured source"
					return
				}
				v.order = append(v.order, id)
			}
		}
	}
	v.failed = ""
}

func visibleBarrier(cmd vk.CommandBuffer, src, dst vk.PipelineStageFlags, read, write vk.AccessFlags) {
	b := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: read, DstAccessMask: write}
	vk.CmdPipelineBarrier(cmd, src, dst, 0, 1, &b, 0, nil, 0, nil)
}

// Optional diagnostic build only. This nested interval is already inside
// opaque and the frame. Never add it to either total.
var timeSurfaceDemand bool

func (v *surfaceVisible) record(g *GPUDevice, state *globalUniformBufferSet, recorder *CommandRecorder, ext vk.Extent2D, view RenderViewFrame) {
	cmd := recorder.buffer
	if timeSurfaceDemand && v.cache != nil {
		// Include both barriers and status transfer. Use ordered endpoints
		// so the interval doesn't start during work preceding the pass.
		defer g.beginGPUTimingAt(cmd, "surface-demand", vc.PipelineStageBottomOfPipeBit).end()
	}
	f := v.field
	idx := g.Painter.currentFrame
	buf := vk.Buffer(v.block.buffer.Handle)
	u := (*GlobalShaderData)(state.mapped[idx])
	const transfer = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	const compute = vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	const graphics = vk.PipelineStageFlags(vc.PipelineStageVertexShaderBit | vc.PipelineStageFragmentShaderBit)
	const shader = vk.AccessFlags(vc.AccessShaderWriteBit | vc.AccessShaderReadBit)
	const copyAccess = vk.AccessFlags(vc.AccessTransferWriteBit | vc.AccessTransferReadBit)
	visibleBarrier(cmd, graphics|compute|transfer, transfer|compute, shader|copyAccess, shader|copyAccess)
	if !v.validExtent(ext) || view.surface != state.surface.scene || view.surface.staleDonor() || len(g.static.late) != 0 || len(g.static.jobs) != 0 || len(g.geometry.compute.frames[idx].jobs) != 0 {
		v.failed = "visible frame changed or has unsupported geometry"
	}
	if v.cache != nil {
		state.surface.stats.CacheDrawBytes = v.cache.drawBytes.Load()
		view.Key().publishSurfaceGIStats(&view.Options, state.surface.stats)
		if v.failed == "" {
			v.recordCache(cmd, u)
		}
		enabled := uint32(1)
		if v.failed != "" || state.surface.settings.ChartCheck == SurfaceChartCacheVertex {
			enabled = 0
		}
		vk.CmdUpdateBuffer(cmd, buf, vk.DeviceSize(4*v.cache.directory), 4, &enabled)
	} else if v.failed == "" && v.requests != nil {
		r := v.requests
		// Discard the previous frame's requests, including every background
		// pixel and inactive bin. The second incident plane is overwritten
		// unconditionally by publication. No host read, copy or wait.
		vk.CmdUpdateBuffer(cmd, buf, 0, vk.DeviceSize(4*len(f.Header)), &f.Header[0])
		vk.CmdUpdateBuffer(cmd, buf, vk.DeviceSize(4*f.CameraOffset), vk.DeviceSize(4*len(f.Camera)), &f.Camera[0])
		vk.CmdFillBuffer(cmd, buf, vk.DeviceSize(4*f.Owners), vk.DeviceSize(4*f.Width*f.Height), 0)
		vk.CmdFillBuffer(cmd, buf, vk.DeviceSize(4*r.Nearest), vk.DeviceSize(8*r.Bins), ^uint32(0))
		if scratch := f.Header[13]; scratch != 0 {
			vk.CmdFillBuffer(cmd, buf, vk.DeviceSize(4*scratch), 4, 0)
			vk.CmdFillBuffer(cmd, buf, vk.DeviceSize(4*(scratch+1)), vk.DeviceSize(4*r.Bins), ^uint32(0))
		}
		visibleBarrier(cmd, transfer|graphics|compute, graphics, copyAccess|shader, shader)
		if err := v.raster.record(cmd, u.View, u.Projection, v.order); err != nil {
			v.failed = err.Error()
		}
		visibleBarrier(cmd, graphics, compute|transfer, shader, shader|copyAccess)
	} else if v.failed == "" {
		if err := v.owner.record(cmd, u.View, u.Projection, v.block.buffer, uint64(4*f.Owners), uint64(v.block.capacity), v.order); err != nil {
			v.failed = err.Error()
		}
	}
	display := [4]uint32{1, uint32(f.Width), firsthit.VisibleTag, uint32(f.Height)}
	if v.failed != "" {
		display[3] = 0
		if v.cache == nil {
			vk.CmdUpdateBuffer(cmd, buf, vk.DeviceSize(4*f.Display), 16, &display[0])
		}
		visibleBarrier(cmd, transfer, graphics, copyAccess, shader)
		state.surface.stats.Fallback = v.failed
		view.Key().publishSurfaceGIStats(&view.Options, state.surface.stats)
		return
	}
	if v.cache == nil {
		vk.CmdUpdateBuffer(cmd, buf, vk.DeviceSize(4*f.Display), 16, &display[0])
		if v.requests == nil {
			vk.CmdUpdateBuffer(cmd, buf, 0, vk.DeviceSize(4*len(f.Header)), &f.Header[0])
			vk.CmdUpdateBuffer(cmd, buf, vk.DeviceSize(4*f.CameraOffset), vk.DeviceSize(4*len(f.Camera)), &f.Camera[0])
		}
		visibleBarrier(cmd, transfer, compute|graphics, copyAccess, shader)
		if v.fresh != nil {
			if !v.fresh.built {
				v.fresh.record(cmd)
				recorder.trackChartUpload(&v.fresh.built)
			}
			for i := range 2 {
				v.kernels[i].bind(cmd)
				vk.CmdDispatch(cmd, (ext.Width+7)/8, (ext.Height+7)/8, 1)
				visibleBarrier(cmd, compute, compute|transfer, shader, shader|copyAccess)
			}
		} else {
			v.kernels[0].bind(cmd)
			group := uint32(16)
			if v.requests != nil {
				group = 8
			}
			vk.CmdDispatch(cmd, (ext.Width+group-1)/group, (ext.Height+group-1)/group, 1)
			if f.Header[13] != 0 {
				visibleBarrier(cmd, compute, compute, shader, shader)
				v.kernels[3].bind(cmd)
				vk.CmdDispatch(cmd, (firsthit.MaxQueries+63)/64, 1, 1)
			}
			if state.surface.settings.Mode == SurfaceGILive {
				visibleBarrier(cmd, compute, compute, shader, shader)
				v.kernels[1].bind(cmd)
				groups := uint32(firsthit.MaxQueries)
				if state.surface.settings.ChartCheck == SurfaceChartFiltered {
					groups = (groups + 7) / 8
				}
				vk.CmdDispatch(cmd, groups, 1, 1)
			}
			visibleBarrier(cmd, compute, compute|transfer, shader, shader|copyAccess)
			v.kernels[2].bind(cmd)
			vk.CmdDispatch(cmd, (ext.Width+7)/8, (ext.Height+7)/8, 1)
		}
	}
	// This is the completed frame's status, never an image or a host wait.
	region := vk.BufferCopy{DstOffset: vk.DeviceSize(idx * 64), Size: 64}
	vk.CmdCopyBuffer(cmd, buf, vk.Buffer(v.feedback.buffer.Handle), 1, &region)
	visibleBarrier(cmd, compute|transfer, graphics|vk.PipelineStageFlags(vc.PipelineStageHostBit), shader|copyAccess, vk.AccessFlags(vc.AccessShaderReadBit|vc.AccessHostReadBit))
	v.pending[idx] = true
	if t := g.timing.Load(); t != nil && t.active != nil {
		slot := t.active
		if slot.receiver != nil {
			slot.surface.Fallback = "multiple visible passes in one timing sample"
		} else {
			slot.surface = state.surface.stats
			slot.surface.SiteCount, slot.surface.SiteFailure = 0, 0
			slot.receiver = v
		}
	}
}

// Called by the timing publisher after the existing frame fence. A
// retired view may have released its mapping before query publication.
func (v *surfaceVisible) completed(frame int, stats *SurfaceGIStats) {
	if frame < 0 || frame >= len(v.pending) || !v.pending[frame] || v.feedback == nil || len(v.feedback.mapped) < (frame+1)*64 {
		stats.Fallback = "visible frame status unavailable"
		return
	}
	row := unsafe.Slice((*uint32)(unsafe.Pointer(&v.feedback.mapped[frame*64])), 16)
	stats.SiteCount, stats.SiteFailure = row[6], row[14]
	if v.cache != nil {
		stats.CacheRejected = row[13]
	}
	if row[14] != 0 || row[6] > firsthit.MaxQueries {
		stats.Fallback = "invalid visible submission"
	}
}
