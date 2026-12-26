// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"slices"
	"sync/atomic"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/patches"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Each identity instance covers a consecutive range of world-space triangles.
// The 24-bit custom index gives its start in the current material directory.
// New and retired TLASes can both reference a group until readers finish.
type patchQueryKey struct {
	mesh  *skySurface
	model matrix.Mat4
}

type patchBottom struct {
	keys    []patchQueryKey
	count   int
	refs    atomic.Int32
	accel   rayStructure
	address uint64
}

type patchQueries struct {
	groups []*patchBottom
	top    rayStructure
	kernel rayEffects
	site   *rayEffects
}

func (q *patchQueries) release(g *GPUDevice) {
	device := vk.Device(g.LogicalDevice.Handle)
	if q.site != nil {
		q.site.destroy(g)
		q.site = nil
	}
	q.kernel.destroy(g)
	q.top.free(device)
	for _, b := range q.groups {
		if b.refs.Add(-1) == 0 {
			b.accel.free(device)
		}
	}
	q.groups = nil
}

// Match whole ranges, not their former global offsets. Inserting a placement
// before a matching group leaves its BLAS valid. A material edit only changes
// the packed directory and TLAS flags, never the geometry in this BLAS.
func queryGroups(objects []surfacePlacement, prev *patchQueries, maxInstances uint64) []*patchBottom {
	const batch = 32
	keys := make([]patchQueryKey, len(objects))
	for i, o := range objects {
		keys[i] = patchQueryKey{o.mesh, o.model}
	}
	byFirst := make(map[patchQueryKey][]*patchBottom)
	if prev != nil {
		for _, b := range prev.groups {
			first := b.keys[0]
			byFirst[first] = append(byFirst[first], b)
		}
	}
	match := func(start int) *patchBottom {
		for _, b := range byFirst[keys[start]] {
			if len(b.keys) <= len(keys)-start && slices.Equal(b.keys, keys[start:start+len(b.keys)]) {
				return b
			}
		}
		return nil
	}
	fresh := func(k []patchQueryKey) *patchBottom {
		b := &patchBottom{keys: slices.Clone(k)}
		for _, v := range k {
			b.count += len(v.mesh.indices) / 3
		}
		return b
	}
	var groups []*patchBottom
	for start := 0; start < len(keys); {
		b := match(start)
		if b == nil {
			end := start + 1
			for end < len(keys) && end-start < batch && match(end) == nil {
				end++
			}
			b = fresh(keys[start:end])
		}
		groups = append(groups, b)
		start += len(b.keys)
	}
	// Repack if a long sequence of edits has fragmented the ranges.
	if uint64(len(groups)) > maxInstances || len(groups) > 2*((len(keys)+batch-1)/batch) {
		groups = nil
		n := max(batch, int((uint64(len(keys))-1)/maxInstances+1))
		for chunk := range slices.Chunk(keys, n) {
			groups = append(groups, fresh(chunk))
		}
	}
	return groups
}

func (q *patchQueries) instances(objects []surfacePlacement) []vk.AccelerationStructureInstanceKHR {
	packed := make([]vk.AccelerationStructureInstanceKHR, len(q.groups))
	first := uint32(0)
	for i, b := range q.groups {
		packed[i] = rayPlacement(matrix.Mat4Identity(), b.address)
		packed[i].InstanceCustomIndexAndMask |= first
		// Evaluate the current materials, even when reusing a previous BLAS.
		// One cutout requires per-hit alpha testing throughout the instance.
		group := objects[:len(b.keys)]
		objects = objects[len(b.keys):]
		if !slices.ContainsFunc(group, func(o surfacePlacement) bool { return o.material.cutoff > 0 }) {
			packed[i].InstanceShaderBindingTableRecordOffsetAndFlags |= vc.GeometryInstanceForceOpaqueBitKHR << 24
		}
		first += uint32(b.count)
	}
	return packed
}

func patchQueryBindings() [2]vk.DescriptorSetLayoutBinding {
	const stage = vk.ShaderStageFlags(vc.ShaderStageComputeBit)
	return [2]vk.DescriptorSetLayoutBinding{
		{Binding: 0, DescriptorType: vc.DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: stage},
		{Binding: 1, DescriptorType: vc.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1, StageFlags: stage},
	}
}

// The parallel kernel reserves storage for exactly two groups of eight
// samples per site. The ordinary kernel handles other Custom budgets and
// grids too large for the device's one-dimensional dispatch limit.
func patchSiteDispatch(s SurfaceGISettings, sites int, limit uint32) (uint32, bool) {
	groups := uint32((sites + 7) / 8)
	if s.Directions == 8 && s.WarmupMultiplier <= 2 && groups <= limit {
		return groups, true
	}
	return uint32((sites + 63) / 64), false
}

func (q *patchQueries) prepare(g *GPUDevice, s *surfaceGPU, block *geometryBlock, count int, prev *patchQueries) error {
	limits := g.LogicalDevice.RayTracingLimits()
	if count < 1 || count > 1<<24 || uint64(count) > limits.MaxPrimitiveCount || limits.MaxInstanceCount < 1 || limits.MinAccelerationStructureScratchOffsetAlignment == 0 {
		return errors.New("surface cache exceeds native acceleration limits")
	}
	code := patches.QueryShader
	if s.settings.transport().Enabled() {
		code = patches.QueryFeedbackShader
	}
	k := &q.kernel
	bindings := patchQueryBindings()
	if err := k.initKernel(g, code, bindings[:], 1, 32); err != nil {
		return err
	}
	if s.settings.transport().Enabled() {
		// Specialize the hot receiver loop separately from filter and probe
		// queries. Both kernels bind the same scene and top-level structure.
		q.site = new(rayEffects)
		groups, parallel := patchSiteDispatch(s.settings, s.stats.Sites, g.PhysicalDevice.Properties.Limits.MaxComputeWorkGroupCount[0])
		siteCode := patches.QuerySiteShader
		if parallel {
			siteCode = patches.QueryParallelShader
		}
		if err := q.site.initKernel(g, siteCode, bindings[:], 1, 32); err != nil {
			return err
		}
		s.stats.PatchSiteGroups = groups
	}
	q.groups = queryGroups(s.scene.objects, prev, limits.MaxInstanceCount)
	for _, b := range q.groups {
		b.refs.Add(1)
	}
	if err := q.build(g, s, count, limits.MinAccelerationStructureScratchOffsetAlignment); err != nil {
		return err
	}

	as := vk.WriteDescriptorSetAccelerationStructureKHR{
		SType:                      vc.StructureTypeWriteDescriptorSetAccelerationStructureKHR,
		AccelerationStructureCount: 1, PAccelerationStructures: &q.top.handle,
	}
	info := [1]vk.DescriptorBufferInfo{bufferInfo(vk.Buffer(block.buffer.Handle), vk.DeviceSize(block.capacity))}
	writes := [2]vk.WriteDescriptorSet{
		prepareSetWriteBuffer(k.sets[0], info[:], 0, vc.DescriptorTypeStorageBuffer),
		{SType: vc.StructureTypeWriteDescriptorSet, PNext: unsafe.Pointer(&as), DstSet: k.sets[0],
			DstBinding: 1, DescriptorType: vc.DescriptorTypeAccelerationStructureKHR, DescriptorCount: 1},
	}
	vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 2, &writes[0], 0, nil)
	if q.site != nil {
		writes[0].DstSet, writes[1].DstSet = q.site.sets[0], q.site.sets[0]
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 2, &writes[0], 0, nil)
		s.stats.CPUBytes += int(unsafe.Sizeof(*q.site))
	}
	return nil
}

func (q *patchQueries) build(g *GPUDevice, s *surfaceGPU, count int, alignment uint32) error {
	device := vk.Device(g.LogicalDevice.Handle)
	var vertices, scratch rayBuffer
	defer vertices.free(device)
	defer scratch.free(device)
	missing := count
	for _, b := range q.groups {
		if b.address != 0 {
			missing -= b.count
		}
	}
	if missing < 0 {
		return errors.New("surface query face count mismatch")
	}
	var dst [][3]float32
	if missing > 0 {
		if err := vertices.ensure(g, vk.DeviceSize(missing)*36, rayInput, true); err != nil {
			return err
		}
		dst = unsafe.Slice((*[3]float32)(vertices.mapped), missing*3)
	}
	type build struct {
		bottom *patchBottom
		info   vk.AccelerationStructureBuildGeometryInfoKHR
		offset uint64
	}
	var builds []build
	var bytes uint64
	faces, cursor := 0, 0
	for _, b := range q.groups {
		faces += b.count
		if b.address != 0 {
			continue
		}
		start := cursor
		for _, o := range b.keys {
			placement := skyObject{model: o.model}
			for _, id := range o.mesh.indices {
				v := placement.point(o.mesh.points[id])
				dst[cursor] = [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
				cursor++
			}
		}
		// VK_INDEX_TYPE_NONE_KHR. Keep the same per-hit alpha test as software.
		const noIndices = 1000165000
		triangles := vk.AccelerationStructureGeometryTrianglesDataKHR{
			SType:        vc.StructureTypeAccelerationStructureGeometryTrianglesDataKHR,
			VertexFormat: vc.FormatR32g32b32Sfloat, VertexStride: 12, MaxVertex: uint32(cursor - start - 1), IndexType: noIndices,
		}
		triangles.VertexData.DeviceAddress = vertices.address + uint64(start)*12
		geom := vk.AccelerationStructureGeometryKHR{
			SType: vc.StructureTypeAccelerationStructureGeometryKHR, GeometryType: vc.GeometryTypeTrianglesKHR,
			Geometry: vk.AccelerationStructureGeometryDataKHR{Triangles: triangles},
		}
		bottom := vk.AccelerationStructureBuildGeometryInfoKHR{
			SType: vc.StructureTypeAccelerationStructureBuildGeometryInfoKHR,
			Type:  vc.AccelerationStructureTypeBottomLevelKHR, Flags: vc.BuildAccelerationStructurePreferFastTraceBitKHR,
			Mode: vc.BuildAccelerationStructureModeBuildKHR, GeometryCount: 1, PGeometries: &geom,
		}
		size := raySizes(g, &bottom, uint32(b.count))
		if err := b.accel.ensure(g, size.AccelerationStructureSize, bottom.Type); err != nil {
			return err
		}
		addr := vk.AccelerationStructureDeviceAddressInfoKHR{
			SType: vc.StructureTypeAccelerationStructureDeviceAddressInfoKHR, AccelerationStructure: b.accel.handle,
		}
		b.address = vk.GetAccelerationStructureDeviceAddressKHR(device, &addr)
		if b.address == 0 {
			return errors.New("surface query BLAS has no address")
		}
		builds = append(builds, build{b, bottom, bytes})
		bytes += rayScratch(uint64(size.BuildScratchSize), alignment)
	}
	if faces != count || cursor != len(dst) {
		return errors.New("surface query triangle count mismatch")
	}
	if len(builds) > 0 {
		if err := scratch.ensure(g, vk.DeviceSize(bytes)+vk.DeviceSize(alignment)-1, rayScratchUsage, false); err != nil {
			return err
		}
	}
	packed := q.instances(s.scene.objects)
	var f rayFrame
	defer f.input.free(device)
	defer f.scratch.free(device)
	top, err := f.prepareTop(g, packed, alignment)
	q.top = f.top
	if err != nil {
		return err
	}
	copy(unsafe.Slice((*vk.AccelerationStructureInstanceKHR)(f.input.mapped), len(packed)), packed)
	s.stats.PatchNativeReusedFaces = count - missing
	s.stats.PatchNativeInputBytes = missing*36 + len(packed)*int(rayInstanceSize)
	s.stats.PatchNativeScratchBytes = int(vertices.allocated + scratch.allocated + f.input.allocated + f.scratch.allocated)
	s.stats.PatchNativeBytes = int(q.top.backing.allocated)
	for _, b := range q.groups {
		s.stats.PatchNativeBytes += int(b.accel.backing.allocated)
		s.stats.CPUBytes += int(unsafe.Sizeof(*b)) + cap(b.keys)*int(unsafe.Sizeof(patchQueryKey{}))
	}
	// Each parallel build writes a disjoint aligned scratch span. The previous
	// generation's immutable groups are still referenced through this TLAS.
	commands := g.beginSingleTimeCommands()
	cmd := commands.buffer
	for i := range builds {
		job := &builds[i]
		f.record(cmd, &job.info, uint32(job.bottom.count), job.bottom.accel.handle, rayScratch(scratch.address, alignment)+job.offset)
	}
	f.sync(cmd, rayBuildStage, rayBuildStage, rayWrite, rayRead|rayWrite)
	f.record(cmd, top, uint32(len(packed)), q.top.handle, rayScratch(f.scratch.address, alignment))
	f.sync(cmd, rayBuildStage, vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit), rayWrite, rayRead)
	return g.endSingleTimeCommands(commands)
}

func (q *patchQueries) bind(cmd vk.CommandBuffer) vk.PipelineLayout {
	return bindPatchKernel(cmd, &q.kernel)
}

func bindPatchKernel(cmd vk.CommandBuffer, k *rayEffects) vk.PipelineLayout {
	layout := vk.PipelineLayout(k.id.pipelineLayout.Handle)
	vk.CmdBindPipeline(cmd, vc.PipelineBindPointCompute, vk.Pipeline(k.id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointCompute, layout, 0, 1, &k.sets[0], 0, nil)
	return layout
}
