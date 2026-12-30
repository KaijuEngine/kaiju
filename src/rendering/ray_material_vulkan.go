package rendering

import (
	"errors"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Mesh allocations already support transfer for ray builds. Secondary hits
// additionally read their attributes via physical storage buffer addresses.
// Staging, uniform and unrelated compute buffers retain their original flags.
func rayMeshBuffer(usage gpu_types.BufferUsageFlags) bool {
	return usage&gpu_types.BufferUsageTransferSrcBit != 0 && usage&(gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndexBufferBit) != 0
}

type rayMeshData struct {
	softwareIndices   []uint32
	rigid             []softwareVertex
	vertices, indices vk.DeviceAddress
	dynamic           []Vertex
}

// Compute traversal needs only these attributes for rigid triangle hits.
// Preserve the full vertex format when skinning may need joints or weights.
type softwareVertex struct {
	position, normal matrix.Vec3
	uv               matrix.Vec2
	color            matrix.Color
}

func (d *rayMeshData) softwareVertexCount() int {
	return len(d.rigid) + len(d.dynamic)
}

func (g *GPUDevice) captureRayMesh(id *MeshId, verts []Vertex, indices []uint32) *rayMeshData {
	if g.rays.software != nil {
		d := &rayMeshData{softwareIndices: slices.Clone(indices)}
		for i := range verts {
			if verts[i].JointWeights != (matrix.Vec4{}) {
				d.captureDynamic(verts)
				return d
			}
		}
		d.rigid = make([]softwareVertex, len(verts))
		for i := range verts {
			v := &verts[i]
			d.rigid[i] = softwareVertex{v.Position, v.Normal, v.UV0, v.Color}
		}
		return d
	}
	return g.rayMeshAddresses(id)
}

func (d *rayMeshData) captureDynamic(verts []Vertex) {
	if d != nil {
		d.rigid = nil
		d.dynamic = append(d.dynamic[:0], verts...)
	}
}

func (g *GPUDevice) rayMeshAddresses(id *MeshId) *rayMeshData {
	if !id.rayTriangles() {
		return nil
	}
	device := vk.Device(g.LogicalDevice.Handle)
	info := vk.BufferDeviceAddressInfo{SType: vc.StructureTypeBufferDeviceAddressInfo, Buffer: vk.Buffer(id.vertexBuffer.Handle)}
	vertices := vk.GetBufferDeviceAddress(device, &info)
	info.Buffer = vk.Buffer(id.indexBuffer.Handle)
	indices := vk.GetBufferDeviceAddress(device, &info)
	if vertices == 0 || indices == 0 {
		return nil
	}
	return &rayMeshData{vertices: vertices, indices: indices}
}

// The acceleration builder and material packer must skip exactly the same
// entries. InstanceId is the position in the compact TLAS instance array.
func (id *MeshId) rayTriangles() bool {
	return id.IsValid() && id.vertexCount > 0 && id.indexCount >= 3 && id.indexCount%3 == 0
}

type rayMaterialSlot struct {
	records, atlas *geometryBlock
	written        int
	vertices       rayBuffer
}

type rayVertexPatch struct {
	record, first int
}

type rayMaterials struct {
	atlasRevision  uint64
	slots          [maxFramesInFlight]rayMaterialSlot
	records, atlas []uint32
	tiles          map[*rayImage]uint32
	diffuseOnly    bool
	responses      map[surfaceSource]uint32
	count          int
	bytes          uint64
	repackAfter    uint64
	dynamic        map[*rayMeshData]int
	patches        []rayVertexPatch
	vertexCount    int
}

func (m *rayMaterials) tile(mat *Material, index int) uint32 {
	image := rayImageAt(mat, index)
	if image == nil {
		return 0
	}
	if offset := m.tiles[image]; offset != 0 {
		return offset
	}
	offset := uint32(len(m.atlas))
	m.tiles[image] = offset
	m.atlas = append(m.atlas, uint32(image.width), uint32(image.height))
	m.atlas = append(m.atlas, image.pixels...)
	return offset
}

const rayMaterialWords = 16

// Bit assignments shared with ray_material.glsl. The original Basic (1)
// and PBR (0) records and joint offsets stay unchanged.
const (
	rayLinearBase uint32 = 1 << iota
	rayStudio
	rayNoVertexTint
	rayLinearEmission
	rayVertexEmission
	rayConstantEmission
	rayScalarOcclusion
	rayScalarRoughness
	rayScalarMetallic
	raySurfaceResponse
)

func (m *rayMaterials) hitTextures(s *rayMaterialSource) (base, normal, orm, emissive, flags uint32) {
	attributes := func(b, n, o int) (uint32, uint32, uint32, uint32, uint32) {
		if m.diffuseOnly {
			src := surfaceSource{rayImageAt(s.material, b), rayImageAt(s.material, o), flags&rayLinearBase != 0}
			return m.surfaceTile(src), 0, 0, emissive, flags | raySurfaceResponse
		}
		return m.tile(s.material, b), m.tile(s.material, n), m.tile(s.material, o), emissive, flags
	}
	r := s.studio
	if r == nil {
		if s.emissive != 0 {
			emissive = m.tile(s.material, 3)
		}
		if s.material != nil && s.material.Shader != nil && s.material.Shader.data.Fragment == "basic.frag.spv" {
			flags = rayLinearBase
		}
		return attributes(0, 1, 2)
	}
	flags = rayStudio
	if r.Base.Linear {
		flags |= rayLinearBase
	}
	if !r.Base.Vertex {
		flags |= rayNoVertexTint
	}
	if r.Emission.Linear {
		flags |= rayLinearEmission
	}
	if r.Emission.Vertex {
		flags |= rayVertexEmission
	}
	if r.Emission.Texture == 0 {
		flags |= rayConstantEmission
	} else if s.emissive|s.emissionGB[0]|s.emissionGB[1] != 0 {
		emissive = m.tile(s.material, r.Emission.Texture-1)
	}
	if r.Occlusion.Texture == 0 {
		flags |= rayScalarOcclusion
	}
	if r.Roughness.Texture == 0 {
		flags |= rayScalarRoughness
	}
	if r.Metallic.Texture == 0 {
		flags |= rayScalarMetallic
	}
	ormSlot := max(r.Occlusion.Texture, r.Roughness.Texture, r.Metallic.Texture)
	return attributes(r.Base.Texture-1, r.NormalMap-1, ormSlot-1)
}

func (m *rayMaterials) appendRecord(item *rayInstance) uint32 {
	id, data := &item.mesh.MeshId, item.mesh.rayData
	if data == nil {
		return 0
	}
	offset := uint32(len(m.records))
	if item.mesh.dynamic || data.dynamic != nil {
		if len(data.dynamic) != int(id.vertexCount) {
			return 0
		}
		if m.dynamic == nil {
			m.dynamic = make(map[*rayMeshData]int)
		}
		first, ok := m.dynamic[data]
		if !ok {
			first = m.vertexCount
			m.dynamic[data] = first
			m.vertexCount += len(data.dynamic)
		}
		m.patches = append(m.patches, rayVertexPatch{int(offset), first})
	}
	return m.appendHit(item, data.vertices, data.indices)
}

// Vulkan passes physical addresses. DXR uses word offsets into a single
// root SRV. Both paths share the material record and skin palette layout.
func (m *rayMaterials) appendHit(item *rayInstance, vertices, indices uint64) uint32 {
	id, s := &item.mesh.MeshId, item.material
	offset := uint32(len(m.records))
	var joints []matrix.Mat4
	if item.pose != nil && len(item.pose.world) > 0 {
		joints = item.pose.world
	}
	base, normal, orm, emissive, flags := m.hitTextures(&s)
	m.records = append(m.records,
		uint32(vertices), uint32(vertices>>32), uint32(indices), uint32(indices>>32),
		id.vertexCount, id.indexCount/3,
		base, normal, orm, emissive,
		s.tint, s.metallic, s.roughness, s.emissive, uint32(len(joints)), flags)
	if len(joints) != 0 {
		at := len(m.records)
		m.records = slices.Grow(m.records, len(joints)*16)[:at+len(joints)*16]
		copyStaticModels(m.records[at:], joints)
	}
	if s.studio != nil {
		m.records = append(m.records, s.tintGB[0], s.tintGB[1], s.emissionGB[0], s.emissionGB[1], s.occlusion)
	}
	m.count++
	return offset
}

func (m *rayMaterials) resetAtlas() {
	m.atlasRevision++
	clear(m.responses)
	if m.tiles == nil {
		m.tiles = make(map[*rayImage]uint32)
	} else {
		clear(m.tiles)
	}
	m.atlas = append(m.atlas[:0], 0)
	for i := range m.slots {
		m.slots[i].written = 0
	}
}

// Consecutive placements of a field share the same record. Only four bytes
// per instance are needed to resolve its mesh, material and optional pose.
func (m *rayMaterials) pack(instances []rayInstance) int {
	return m.packWith(instances, m.appendRecord)
}

func (m *rayMaterials) packWith(instances []rayInstance, appendRecord func(*rayInstance) uint32) int {
	if len(m.atlas) == 0 {
		m.resetAtlas()
	}
	m.count = 0
	if m.vertexCount != 0 {
		clear(m.dynamic)
		m.patches = m.patches[:0]
		m.vertexCount = 0
	}
	m.records = slices.Grow(m.records[:0], len(instances))[:len(instances)]
	n := 0
	var last *rayInstance
	var offset uint32
	for i := range instances {
		item := &instances[i]
		if item.mesh == nil {
			continue
		}
		if last == nil || item.mesh != last.mesh || item.pose != last.pose || item.material != last.material {
			if !item.mesh.MeshId.rayTriangles() {
				continue
			}
			offset = appendRecord(item)
			last = item
		}
		m.records[n] = offset
		n++
	}
	clear(m.records[n:len(instances)])
	m.bytes = uint64(len(m.records)+len(m.atlas))*4 + uint64(m.vertexCount)*uint64(rayVertexSize)
	return n
}

// UpdateDynamicMeshVertices can overwrite the raster vertex stream while
// earlier submissions still trace hits. Copy each distinct stream into the
// retired slot's coherent allocation before queue submission. Index buffers
// and static meshes stay shared across submissions.
func (m *rayMaterials) snapshotVertices(g *GPUDevice, f *rayMaterialSlot) error {
	size := vk.DeviceSize(m.vertexCount) * rayVertexSize
	if err := f.vertices.ensure(g, size, rayScratchUsage, true); err != nil {
		return err
	}
	dst := unsafe.Slice((*gpuVertex)(f.vertices.mapped), m.vertexCount)
	for data, first := range m.dynamic {
		copyGPUVertices(dst[first:], data.dynamic)
	}
	for _, p := range m.patches {
		address := f.vertices.address + vk.DeviceAddress(vk.DeviceSize(p.first)*rayVertexSize)
		m.records[p.record] = uint32(address)
		m.records[p.record+1] = uint32(address >> 32)
	}
	return nil
}

// Keep atlas pages stable across camera motion. Once an atlas would exceed
// its budget, discard old texture references and repack just the current
// scene. Each retired GPU slot receives only its missing suffix.
func (m *rayMaterials) upload(g *GPUDevice, slot int, instances []rayInstance) error {
	m.diffuseOnly = g.rays.settings.GlobalIllumination && !g.rays.settings.Reflections
	limit := uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	pack := m.appendRecord
	if sw := g.rays.software; sw != nil {
		pack = func(item *rayInstance) uint32 {
			vertices, indices := sw.tree.meshOffsets(item)
			posed := *item
			posed.pose = nil // software geometry already includes skinning
			return m.appendHit(&posed, vertices, indices)
		}
	}
	n := m.packWith(instances, pack)
	if uint64(len(m.atlas))*4 > min(limit, max(m.repackAfter, 64<<20)) {
		m.resetAtlas()
		n = m.packWith(instances, pack)
		// A scene with over 64 MiB of live tiles must not compact every
		// frame. Allow 50% growth over its actual working set.
		m.repackAfter = uint64(len(m.atlas)) * 6
	}
	if n == 0 || n != g.rays.accel.stats.Instances {
		return errors.New("ray material table does not match TLAS")
	}
	if uint64(len(m.atlas))*4 > limit || uint64(len(m.records))*4 > limit {
		return errors.New("ray material buffers exceed storage range")
	}
	f := &m.slots[slot]
	if m.vertexCount != 0 {
		if err := m.snapshotVertices(g, f); err != nil {
			return err
		}
	} else if f.vertices.mapped != nil {
		f.vertices.free(vk.Device(g.LogicalDevice.Handle))
	}
	if !uploadRayWords(g, &f.records, m.records, 0) || !uploadRayWords(g, &f.atlas, m.atlas, f.written) {
		return errors.New("allocating ray material data")
	}
	f.written = len(m.atlas)
	return nil
}

func uploadRayWords(g *GPUDevice, dst **geometryBlock, words []uint32, start int) bool {
	size := len(words) * 4
	if *dst == nil || (*dst).capacity < size {
		if *dst != nil {
			(*dst).destroy(g)
		}
		// Round growth up for scenes adding small batches of new materials.
		capacity := min((size+65535)&^65535, int(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange))
		*dst = allocateGeometryBlock(g, capacity, gpu_types.BufferUsageStorageBufferBit, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		if *dst == nil {
			return false
		}
		start = 0
	}
	copy(unsafe.Slice((*uint32)(unsafe.Pointer(&(*dst).mapped[0])), len(words))[start:], words[start:])
	return true
}

func (r *rayRenderer) materialBuffers(slot int) [2]vk.DescriptorBufferInfo {
	m := &r.materials
	f := &m.slots[slot]
	return [2]vk.DescriptorBufferInfo{
		bufferInfo(vk.Buffer(f.records.buffer.Handle), vk.DeviceSize(len(m.records)*4)),
		bufferInfo(vk.Buffer(f.atlas.buffer.Handle), vk.DeviceSize(len(m.atlas)*4)),
	}
}

func (m *rayMaterials) destroy(g *GPUDevice) {
	for i := range m.slots {
		f := &m.slots[i]
		f.vertices.free(vk.Device(g.LogicalDevice.Handle))
		if f.records != nil {
			f.records.destroy(g)
		}
		if f.atlas != nil {
			f.atlas.destroy(g)
		}
	}
	*m = rayMaterials{}
}
