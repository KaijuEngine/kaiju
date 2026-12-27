/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package rendering

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type rayAccelStats struct {
	RetirementBytes                              uint64
	BLASCompactions                              int
	CompactionBytes                              uint64
	WarmHits                                     int
	WarmBytes                                    uint64
	BLASCount, BLASBuilds, TLASBuilds, Instances int
	BLASRefits, AnimatedInstances                int
	Bytes                                        uint64
}

type rayMeshKey struct {
	mesh              *Mesh
	vertices, indices vk.Buffer
	revision          uint64
	pose              *rayPose
	slot              int
	masked            bool
}

func (item *rayInstance) meshKey(slot int) rayMeshKey {
	m := item.mesh
	key := rayMeshKey{mesh: m, vertices: vk.Buffer(m.MeshId.vertexBuffer.Handle), indices: vk.Buffer(m.MeshId.indexBuffer.Handle), masked: item.mask != 0, pose: item.pose}
	if m.dynamic || item.pose != nil {
		// Mutable BLAS can only be updated in a fence-cleared slot. Other
		// slots may still be tracing rays against their previous poses.
		key.slot = slot + 1
	}
	if !m.dynamic {
		key.revision = m.rayRevision()
	}
	return key
}

type rayBLAS struct {
	compactSize                vk.DeviceSize
	copying                    *rayCompactCopy
	idleKey                    rayIdleKey
	older, newer               *rayBLAS
	idleSince                  uint64
	structure                  rayStructure
	address                    vk.DeviceAddress
	slots                      uint16
	built                      bool
	meshRevision, poseRevision uint64
	scratch                    vk.DeviceSize
}

type rayBuild struct {
	compact         bool
	blas            *rayBLAS
	mesh            MeshId
	mutable, masked bool
	pose            *rayPose
	meshRevision    uint64
	push            raySkinPush
}

type rayFrame struct {
	compaction     *rayCompactSlot
	top            rayStructure
	input, scratch rayBuffer
	// BLAS build inputs and scratch can be large. Release both as soon as
	// this slot's fence signals if there are no more meshes to upload.
	staging, bottomScratch rayBuffer
	palette                rayBuffer
	previous               []vk.AccelerationStructureInstanceKHR
	// Keep the Vulkan command parameters resident. Converting addresses for
	// native calls otherwise moves the locals to the Go heap on every refit.
	topInfo        vk.AccelerationStructureBuildGeometryInfoKHR
	geometry       vk.AccelerationStructureGeometryKHR
	buildRange     vk.AccelerationStructureBuildRangeInfoKHR
	ranges         *vk.AccelerationStructureBuildRangeInfoKHR
	barrier        vk.MemoryBarrier
	bottom         rayBLASBatch
	verts, indices vk.BufferCopy
}

type rayAccel struct {
	retirement  rayRetirement
	refitPrimed bool
	compact     bool
	warm        rayWarmCache
	cache       map[rayMeshKey]*rayBLAS
	frames      [maxFramesInFlight]rayFrame
	pending     []rayBuild
	packed      []vk.AccelerationStructureInstanceKHR
	stats       rayAccelStats
	skin        *Shader
}

// Vulkan consumes a row-major 3x4 affine matrix. Kaiju stores the columns
// contiguously, including translation at indices 12..14.
func rayPlacement(model matrix.Mat4, address uint64) vk.AccelerationStructureInstanceKHR {
	var p vk.AccelerationStructureInstanceKHR
	for r := range 3 {
		p.Transform[r] = [4]float32{float32(model[r]), float32(model[4+r]), float32(model[8+r]), float32(model[12+r])}
	}
	p.InstanceCustomIndexAndMask = 0xff000000
	p.InstanceShaderBindingTableRecordOffsetAndFlags = vc.GeometryInstanceTriangleFacingCullDisableBitKHR << 24
	p.AccelerationStructureReference = address
	return p
}

func (s *rayAccel) beginSlot(slot int) {
	s.warm.frame++
	s.stats = rayAccelStats{}
	clear(s.pending)
	s.pending = s.pending[:0]
	s.packed = s.packed[:0]
	if s.cache == nil {
		s.cache = make(map[rayMeshKey]*rayBLAS)
	}
	for _, b := range s.cache {
		b.slots &^= 1 << slot
	}
}

// Each BLAS is owned by the union of the in-flight slots that referenced
// it. The current slot's old references were dropped after its fence wait.
func (s *rayAccel) retire(device vk.Device) {
	for k, b := range s.cache {
		if b.slots == 0 {
			if !s.warm.keep(k, b) {
				b.release(device)
			}
			delete(s.cache, k)
		}
	}
	s.warm.trim(device)
	s.stats.WarmBytes = s.warm.bytes
}

func (s *rayAccel) collect(g *GPUDevice, slot int, instances []rayInstance, limits vk.PhysicalDeviceAccelerationStructurePropertiesKHR) (inputSize, scratchSize vk.DeviceSize, err error) {
	var last *rayInstance
	var address vk.DeviceAddress
	for i := range instances {
		item := &instances[i]
		m := item.mesh
		if m == nil {
			continue
		}
		if item.mask > 0xffffff {
			return 0, 0, errors.New("ray alpha offset exceeds 24 bits")
		}
		if last == nil || m != last.mesh || last.pose != item.pose || (last.mask == 0) != (item.mask == 0) {
			id := m.MeshId
			if !id.rayTriangles() {
				continue
			}
			if uint64(id.indexCount/3) > limits.MaxPrimitiveCount {
				return 0, 0, errors.New("ray mesh exceeds Vulkan triangle limit")
			}
			key := item.meshKey(slot)
			b := s.cache[key]
			if b == nil {
				b = s.warm.take(key)
				if b == nil {
					b = new(rayBLAS)
				} else {
					s.stats.WarmHits++
				}
				s.cache[key] = b
			}
			if b.slots&(1<<slot) == 0 {
				b.slots |= 1 << slot
				s.stats.BLASCount++
				if !b.built || (m.dynamic && m.rayRevision() != b.meshRevision) || (item.pose != nil && item.pose.revision != b.poseRevision) {
					build := rayBuild{blas: b, mesh: id, pose: item.pose, mutable: key.slot != 0, masked: key.masked, meshRevision: m.rayRevision()}
					build.compact = s.compact && !build.mutable
					scratch, err := build.prepare(g)
					if err != nil {
						return 0, 0, err
					}
					inputSize = max(inputSize, build.inputBytes())
					scratchSize = max(scratchSize, scratch)
					s.pending = append(s.pending, build)
				}
			}
			last, address = item, b.address
		}
		if m.dynamic || item.pose != nil {
			s.stats.AnimatedInstances++
		}
		p := rayPlacement(item.model, address)
		p.InstanceCustomIndexAndMask |= item.mask
		s.packed = append(s.packed, p)
	}
	return inputSize, scratchSize, nil
}

func (s *rayAccel) updateMemoryStats() {
	var total, pending vk.DeviceSize
	for _, b := range s.cache {
		total += b.structure.backing.allocated
	}
	for i := range s.frames {
		f := &s.frames[i]
		total += f.top.backing.allocated + f.input.allocated + f.scratch.allocated + f.staging.allocated + f.bottomScratch.allocated
		total += f.palette.allocated
		if f.compaction != nil {
			pending += f.compaction.bytes()
		}
	}
	s.stats.WarmBytes = s.warm.bytes
	s.stats.CompactionBytes = uint64(pending)
	s.stats.RetirementBytes = s.retirement.bytes()
	s.stats.Bytes = uint64(total+pending) + s.warm.bytes + s.stats.RetirementBytes
}

// Material and shader allocations can trigger eviction after build has
// finished. Discarded copies are still live until their slot's fence.
func (s *rayAccel) flushWarm(device vk.Device) {
	s.warm.flush(device)
	s.updateMemoryStats()
}

func (s *rayAccel) destroy(g *GPUDevice) {
	device := vk.Device(g.LogicalDevice.Handle)
	s.retirement.destroy()
	s.warm.flush(device)
	for i := range s.frames {
		f := &s.frames[i]
		if f.compaction != nil {
			f.compaction.destroy(device)
		}
		f.top.free(device)
		f.input.free(device)
		f.scratch.free(device)
		f.staging.free(device)
		f.bottomScratch.free(device)
		f.palette.free(device)
	}
	if s.skin != nil {
		g.releaseShaderHandle(s.skin.RenderId)
	}
	for _, b := range s.cache {
		b.structure.free(device)
	}
	*s = rayAccel{}
}

const (
	rayBuildStage    vk.PipelineStageFlags = vc.PipelineStageAccelerationStructureBuildBitKHR
	rayTransferStage vk.PipelineStageFlags = vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	rayRead          vk.AccessFlags        = vc.AccessAccelerationStructureReadBitKHR
	rayWrite         vk.AccessFlags        = vc.AccessAccelerationStructureWriteBitKHR
	rayInput         vk.BufferUsageFlags   = vc.BufferUsageAccelerationStructureBuildInputReadOnlyBitKHR
	rayScratchUsage  vk.BufferUsageFlags   = vk.BufferUsageFlags(vc.BufferUsageStorageBufferBit)
	rayVertexSize                          = vk.DeviceSize(unsafe.Sizeof(gpuVertex{}))
	rayInstanceSize                        = vk.DeviceSize(unsafe.Sizeof(vk.AccelerationStructureInstanceKHR{}))
)

func (f *rayFrame) sync(cmd vk.CommandBuffer, from, to vk.PipelineStageFlags, src, dst vk.AccessFlags) {
	f.barrier = vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: src, DstAccessMask: dst}
	vk.CmdPipelineBarrier(cmd, from, to, 0, 1, &f.barrier, 0, nil, 0, nil)
}

func rayScratch(address vk.DeviceAddress, alignment uint32) vk.DeviceAddress {
	mask := uint64(alignment) - 1
	return (address + mask) &^ mask
}

func raySizes(g *GPUDevice, info *vk.AccelerationStructureBuildGeometryInfoKHR, count uint32) vk.AccelerationStructureBuildSizesInfoKHR {
	size := vk.AccelerationStructureBuildSizesInfoKHR{SType: vc.StructureTypeAccelerationStructureBuildSizesInfoKHR}
	vk.GetAccelerationStructureBuildSizesKHR(vk.Device(g.LogicalDevice.Handle), vc.AccelerationStructureBuildTypeDeviceKHR, info, &count, &size)
	return size
}

func (f *rayFrame) record(cmd vk.CommandBuffer, info *vk.AccelerationStructureBuildGeometryInfoKHR, count uint32, dst vk.AccelerationStructureKHR, scratch vk.DeviceAddress) {
	info.DstAccelerationStructure = dst
	info.ScratchData.DeviceAddress = scratch
	f.buildRange = vk.AccelerationStructureBuildRangeInfoKHR{PrimitiveCount: count}
	f.ranges = &f.buildRange
	vk.CmdBuildAccelerationStructuresKHR(cmd, 1, info, &f.ranges)
}

func (b *rayBuild) vertexBytes() vk.DeviceSize {
	return vk.DeviceSize(b.mesh.vertexCount) * rayVertexSize
}
func (b *rayBuild) inputBytes() vk.DeviceSize {
	return b.vertexBytes() + vk.DeviceSize(b.mesh.indexCount)*4
}

func (b *rayBuild) info(address vk.DeviceAddress, geometry *vk.AccelerationStructureGeometryKHR) vk.AccelerationStructureBuildGeometryInfoKHR {
	triangles := vk.AccelerationStructureGeometryTrianglesDataKHR{
		SType:        vc.StructureTypeAccelerationStructureGeometryTrianglesDataKHR,
		VertexFormat: vc.FormatR32g32b32Sfloat, VertexStride: rayVertexSize, MaxVertex: b.mesh.vertexCount - 1,
		IndexType: vc.IndexTypeUint32,
	}
	triangles.VertexData.DeviceAddress = address + uint64(unsafe.Offsetof(gpuVertex{}.Position))
	triangles.IndexData.DeviceAddress = address + uint64(b.vertexBytes())
	*geometry = vk.AccelerationStructureGeometryKHR{
		SType: vc.StructureTypeAccelerationStructureGeometryKHR, GeometryType: vc.GeometryTypeTrianglesKHR,
		Geometry: vk.AccelerationStructureGeometryDataKHR{Triangles: triangles},
	}
	if !b.masked {
		geometry.Flags = vc.GeometryOpaqueBitKHR
	}
	info := vk.AccelerationStructureBuildGeometryInfoKHR{
		SType: vc.StructureTypeAccelerationStructureBuildGeometryInfoKHR,
		Type:  vc.AccelerationStructureTypeBottomLevelKHR, Flags: vc.BuildAccelerationStructurePreferFastTraceBitKHR,
		Mode: vc.BuildAccelerationStructureModeBuildKHR, GeometryCount: 1,
		PGeometries: geometry,
	}
	if b.compact {
		info.Flags |= vc.BuildAccelerationStructureAllowCompactionBitKHR
	}
	if b.mutable {
		info.Flags = vc.BuildAccelerationStructurePreferFastBuildBitKHR | vc.BuildAccelerationStructureAllowUpdateBitKHR
		if b.blas.built {
			info.Mode = vc.BuildAccelerationStructureModeUpdateKHR
			info.SrcAccelerationStructure = b.blas.structure.handle
		}
	}
	return info
}

func (b *rayBuild) prepare(g *GPUDevice) (vk.DeviceSize, error) {
	if b.blas.built {
		return b.blas.scratch, nil
	}
	info := b.info(0, new(vk.AccelerationStructureGeometryKHR))
	size := raySizes(g, &info, b.mesh.indexCount/3)
	if err := b.blas.structure.ensure(g, size.AccelerationStructureSize, info.Type); err != nil {
		return 0, err
	}
	addr := vk.AccelerationStructureDeviceAddressInfoKHR{SType: vc.StructureTypeAccelerationStructureDeviceAddressInfoKHR, AccelerationStructure: b.blas.structure.handle}
	b.blas.address = vk.GetAccelerationStructureDeviceAddressKHR(vk.Device(g.LogicalDevice.Handle), &addr)
	if b.blas.address == 0 {
		return 0, errors.New("missing bottom-level structure address")
	}
	b.blas.scratch = max(size.BuildScratchSize, size.UpdateScratchSize)
	return b.blas.scratch, nil
}

// Refit only transform changes. Rebuilding on a changed BLAS list lets us
// retire the previous slot's meshes without reading the old TLAS again.
func (f *rayFrame) canRefit(next []vk.AccelerationStructureInstanceKHR) bool {
	if len(next) != len(f.previous) || len(next) == 0 {
		return false
	}
	for i := range next {
		if next[i].AccelerationStructureReference != f.previous[i].AccelerationStructureReference {
			return false
		}
	}
	return true
}

func (f *rayFrame) prepareTop(g *GPUDevice, packed []vk.AccelerationStructureInstanceKHR, alignment uint32) (*vk.AccelerationStructureBuildGeometryInfoKHR, error) {
	count := uint32(len(packed))
	info := &f.topInfo
	if err := f.input.ensure(g, vk.DeviceSize(count)*rayInstanceSize, rayInput, true); err != nil {
		return info, err
	}
	instances := vk.AccelerationStructureGeometryInstancesDataKHR{SType: vc.StructureTypeAccelerationStructureGeometryInstancesDataKHR}
	instances.Data.DeviceAddress = f.input.address
	f.geometry = vk.AccelerationStructureGeometryKHR{
		SType: vc.StructureTypeAccelerationStructureGeometryKHR, GeometryType: vc.GeometryTypeInstancesKHR,
		Geometry: vk.InstancesGeometryData(instances),
	}
	*info = vk.AccelerationStructureBuildGeometryInfoKHR{
		SType: vc.StructureTypeAccelerationStructureBuildGeometryInfoKHR,
		Type:  vc.AccelerationStructureTypeTopLevelKHR, Flags: vc.BuildAccelerationStructurePreferFastBuildBitKHR | vc.BuildAccelerationStructureAllowUpdateBitKHR,
		Mode: vc.BuildAccelerationStructureModeBuildKHR, GeometryCount: 1,
		PGeometries: &f.geometry,
	}
	if f.canRefit(packed) {
		info.Mode = vc.BuildAccelerationStructureModeUpdateKHR
		info.SrcAccelerationStructure = f.top.handle
		return info, nil
	}
	size := raySizes(g, info, count)
	if err := f.top.ensure(g, size.AccelerationStructureSize, info.Type); err != nil {
		return info, err
	}
	return info, f.scratch.ensure(g, max(size.BuildScratchSize, size.UpdateScratchSize)+vk.DeviceSize(alignment)-1, rayScratchUsage, false)
}

// build records once per fence-cleared slot on the graphics queue, before
// the trace pass. All required build allocations precede recording, so
// fallback can never leave a partially recorded BLAS batch.
func (s *rayAccel) build(g *GPUDevice, cmd vk.CommandBuffer, slot int, instances []rayInstance) (result vk.AccelerationStructureKHR, err error) {
	s.beginSlot(slot)
	if s.warm.frame == 1 && g.PhysicalDevice.handle != nil {
		s.warm.configure(&g.PhysicalDevice)
		s.compact = s.warm.limit > 0 && s.warm.maxEntries > 0 && vk.HasRayCompactionCommands(vk.PhysicalDevice(g.PhysicalDevice.handle))
	}
	f := &s.frames[slot]
	device := vk.Device(g.LogicalDevice.Handle)
	// Avoid competing with driver frees from the last submission. Only
	// defer optional allocations, never a build needed by the current view.
	busy := s.retirement.bytes() != 0
	if f.compaction != nil {
		f.compaction.resolve(device, &s.retirement)
	}
	defer func() {
		if result == nil {
			f.previous = f.previous[:0]
		}
		s.retire(device)
		// Avoid adding maintenance work to frames building new geometry.
		if err == nil && !busy && s.warm.nextCompact != nil && len(s.pending) == 0 {
			s.stats.BLASCompactions = f.compactIdle(g, cmd, &s.warm)
		}
		s.updateMemoryStats()
	}()
	limits := g.LogicalDevice.RayTracingLimits()
	alignment := limits.MinAccelerationStructureScratchOffsetAlignment
	if uint64(len(instances)) > limits.MaxInstanceCount {
		return nil, errors.New("ray scene exceeds Vulkan instance limit")
	}
	inputBytes, scratchBytes, err := s.collect(g, slot, instances, limits)
	if err != nil {
		return nil, err
	}
	s.stats.Instances = len(s.packed)
	if s.stats.AnimatedInstances == 0 {
		f.palette.free(device)
	}
	if len(s.pending) == 0 {
		if len(s.packed) == 0 {
			// The final mesh upload can come due on the cut itself.
			// Hand its buffers to the same worker as the idle TLAS.
			s.retirement.buffer(device, &f.staging)
			s.retirement.buffer(device, &f.bottomScratch)
			// Leave the candidates intact during the grace visit and
			// while releasing a TLAS as large as a full copy budget.
			busy = busy || f.top.backing.allocated >= rayCompactBudget ||
				len(f.previous) != 0 && len(s.cache) > rayCompactCopies
			f.retireIdleTop(device, &s.retirement)
			return nil, nil
		}
		if s.stats.AnimatedInstances == 0 {
			f.staging.free(device)
			f.bottomScratch.free(device)
		}
		if slices.Equal(f.previous, s.packed) {
			return f.top.handle, nil
		}
	} else {
		if err := f.prepareBottom(g, s.pending, alignment, inputBytes, scratchBytes); err != nil {
			return nil, err
		}
		if err := s.prepareSkin(g, f); err != nil {
			return nil, err
		}
	}
	count := uint32(len(s.packed))
	top, err := f.prepareTop(g, s.packed, alignment)
	if err != nil {
		return nil, err
	}
	copy(unsafe.Slice((*vk.AccelerationStructureInstanceKHR)(f.input.mapped), len(s.packed)), s.packed)
	f.previous = append(f.previous[:0], s.packed...)

	if len(s.pending) != 0 {
		f.sync(cmd, rayTransferStage, rayTransferStage, vk.AccessFlags(vc.AccessTransferWriteBit), vk.AccessFlags(vc.AccessTransferReadBit))
		f.recordBottom(cmd, s, alignment)
		if s.compact {
			f.querySizes(device, cmd, s.pending)
		}
	}
	// Also covers BLAS built by an earlier submission and TLAS refits.
	f.sync(cmd, rayBuildStage, rayBuildStage, rayWrite, rayRead|rayWrite)
	scratch := rayScratch(f.scratch.address, alignment)
	f.recordTop(g, cmd, top, count, scratch)
	s.stats.TLASBuilds = 1
	// The first native UPDATE command can take hundreds of milliseconds
	// to record, even on a small scene. Pay that first-use cost with the
	// initial build, before interactive motion. The input is unchanged,
	// and prepareTop reserves scratch for the larger of both operations.
	if !s.refitPrimed {
		if top.Mode == vc.BuildAccelerationStructureModeBuildKHR {
			f.sync(cmd, rayBuildStage, rayBuildStage, rayWrite, rayRead|rayWrite)
			top.Mode = vc.BuildAccelerationStructureModeUpdateKHR
			top.SrcAccelerationStructure = f.top.handle
			f.recordTop(g, cmd, top, count, scratch)
			s.stats.TLASBuilds++
		}
		s.refitPrimed = true
	}
	trace := vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit | vc.PipelineStageFragmentShaderBit)
	if g.LogicalDevice.RayPipelineEnabled() {
		trace |= vc.PipelineStageRayTracingShaderBitKHR
	}
	f.sync(cmd, rayBuildStage, trace, rayWrite, rayRead)
	return f.top.handle, nil
}

func (f *rayFrame) recordTop(g *GPUDevice, cmd vk.CommandBuffer, top *vk.AccelerationStructureBuildGeometryInfoKHR, count uint32, scratch vk.DeviceAddress) {
	if t := g.timing.Load(); t != nil && t.active != nil {
		start := t.clock.Elapsed()
		f.record(cmd, top, count, f.top.handle, scratch)
		t.active.cpu.TLASRecord += t.clock.Elapsed() - start
	} else {
		f.record(cmd, top, count, f.top.handle, scratch)
	}
}
