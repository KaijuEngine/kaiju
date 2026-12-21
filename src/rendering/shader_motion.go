package rendering

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// A programmable vertex stage must be evaluated with the parameters, pose
// and view clock that produced the image being reprojected. A simulation
// tick or the preceding swapchain slot need not correspond to that image.
type shaderMotionKey struct {
	rigidMotionKey
	material *Material
	vertex   *ShaderLayoutGroup
}

type shaderMotionSample struct {
	record, joints []byte
	revision       uint32
}

type shaderMotionPoses struct {
	camera    matrix.Vec4 // xyz and shader time
	lightSlot int
	poses     map[shaderMotionKey]shaderMotionSample
	data      []byte
}

type shaderMotionDraw struct {
	current, previous shaderMotionSample
}

type shaderMotionBatch struct {
	material     *Material
	mesh         *Mesh
	first, count int
	images       []gpu_types.DescriptorImageInfo
	textures     []*Texture
}

type shaderMotionFrame struct {
	previous, pending shaderMotionPoses
	lights            [2][MaxLocalLights]GPULightInfo
	lightsChanged     bool
	uploadLights      bool
	draws             []shaderMotionDraw
	batches           []shaderMotionBatch
	images            []gpu_types.DescriptorImageInfo
	invalid           bool
}

func (m *shaderMotionFrame) reset() {
	clear(m.pending.poses)
	m.pending.data = m.pending.data[:0]
	clear(m.draws)
	m.draws = m.draws[:0]
	clear(m.batches)
	m.batches = m.batches[:0]
	m.images = m.images[:0]
	m.invalid = false
	m.lightsChanged = false
	m.uploadLights = false
}

// Keep the last submitted array until the poses swap. A discarded recording
// can overwrite the other slot without changing the source for reprojection.
func (m *shaderMotionFrame) captureLights(lights *[MaxLocalLights]GPULightInfo) {
	m.lightsChanged = *lights != m.lights[m.previous.lightSlot]
	m.pending.lightSlot = m.previous.lightSlot ^ 1
	m.lights[m.pending.lightSlot] = *lights
}

func (m *shaderMotionFrame) hasChanges() bool {
	return m.invalid || len(m.draws) != 0 || len(m.previous.poses) != len(m.pending.poses)
}

func (m *shaderMotionFrame) capture(companion *Material, group *DrawInstanceGroup, state *DrawInstanceViewState, history bool, base rigidMotionKey) {
	surface := group.MaterialInstance
	shader := &surface.Shader.data
	layout := shader.InstanceLayout
	if companion.Shader == nil || layout == nil || len(layout.Attributes) < 4 || int(layout.Stride) > group.instanceSize {
		m.invalid = true
		return
	}
	var palettes []byte
	if shader.DescriptorCount(jointBinding, vc.DescriptorTypeStorageBuffer) != 0 {
		palettes = motionPalettes(state)
		if palettes == nil {
			m.invalid = true
			return
		}
	}
	n := companion.Shader.data.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler)
	var images []gpu_types.DescriptorImageInfo
	var textures []*Texture
	if surface.Shader.frameProgram != nil {
		if n > len(surface.Textures) {
			m.invalid = true
			return
		}
		textures = surface.Textures[:n]
	} else if n > len(state.imageInfos) {
		m.invalid = true
		return
	} else {
		images = state.imageInfos[:n]
	}
	p := &m.pending
	if p.poses == nil {
		p.poses = make(map[shaderMotionKey]shaderMotionSample, state.visibleCount)
	}
	a, b := p.camera, m.previous.camera
	lightChanged := companion.motionLight && m.lightsChanged
	animated := lightChanged || companion.motionTime && a[3] != b[3] || companion.motionView && (a[0] != b[0] || a[1] != b[1] || a[2] != b[2])
	mesh := group.Mesh
	key := shaderMotionKey{rigidMotionKey: base, material: surface, vertex: companion.Shader.data.SelectLayout("Vertex")}
	first := len(m.draws)
	for i, instance := range state.visible[:state.visibleCount] {
		key.instance = instance.Base()
		raw := state.frameData.raw[i*group.instanceSize:][:layout.Stride]
		start := len(p.data)
		size := len(layout.Attributes) * jointHeaderSize
		p.data = slices.Grow(p.data, size)[:start+size]
		record := p.data[start:]
		// Expand packed scalar/vector attributes to one uvec4 per location.
		// Never compare padding from the original instance buffer.
		copy(record[:mat4Size], raw[:mat4Size])
		clear(record[mat4Size:])
		for j, attr := range layout.Attributes[4:] {
			copy(record[mat4Size+j*jointHeaderSize:], raw[attr.Offset:attr.Offset+defTypes[attr.Type].size])
		}
		current := shaderMotionSample{record: record, revision: mesh.geometryRevision}
		if palettes != nil {
			header := palettes[i*jointHeaderSize:]
			count := int(binary.NativeEndian.Uint32(header[4:]))
			if count > 0 {
				at := int(binary.NativeEndian.Uint32(header)) * jointHeaderSize
				start = len(p.data)
				p.data = append(p.data, palettes[at:at+count*mat4Size]...)
				current.joints = p.data[start:]
			}
		}
		p.poses[key] = current
		if !history {
			continue
		}
		prev := m.previous.poses[key]
		// Both evaluations use today's vertex stream.
		if prev.revision != current.revision ||
			len(prev.record) != len(record) || len(prev.joints) != len(current.joints) {
			prev = shaderMotionSample{}
		} else if !animated && bytes.Equal(record, prev.record) && bytes.Equal(current.joints, prev.joints) {
			continue
		}
		m.draws = append(m.draws, shaderMotionDraw{current, prev})
	}
	if count := len(m.draws) - first; count > 0 {
		m.uploadLights = m.uploadLights || lightChanged
		at := len(m.images)
		m.images = append(m.images, images...)
		m.batches = append(m.batches, shaderMotionBatch{
			material: companion, mesh: mesh, first: first, count: count,
			images: m.images[at:], textures: textures,
		})
	}
}

// Set 0 binding 4 starts with previous VP and camera/time. Each draw
// indexes two uvec4 headers by gl_InstanceIndex before the packed records.
var motionLightsPlan = newGPUPackPlan(reflect.TypeFor[[MaxLocalLights]GPULightInfo]())

const shaderMotionPrefix = mat4Size + jointHeaderSize

func (m *shaderMotionFrame) uploadSize(limit uint32) int {
	return m.drawSize(m.draws, limit)
}

func (m *shaderMotionFrame) drawSize(draws []shaderMotionDraw, limit uint32) int {
	size := uint64(shaderMotionPrefix) + uint64(len(draws))*2*jointHeaderSize
	if m.uploadLights {
		size += uint64(motionLightsPlan.size)
	}
	for i := range draws {
		d := &draws[i]
		size += uint64(len(d.current.record) + len(d.previous.record) + len(d.current.joints) + len(d.previous.joints))
	}
	if size > uint64(limit) || size > uint64(^uint(0)>>1) {
		return 0
	}
	return int(size)
}

func (m *shaderMotionFrame) pack(dst []byte, previousVP matrix.Mat4) {
	m.packDraws(dst, previousVP, m.draws)
}

func (m *shaderMotionFrame) packDraws(dst []byte, previousVP matrix.Mat4, draws []shaderMotionDraw) {
	*(*gpuMat4)(unsafe.Pointer(&dst[0])) = packMat4(previousVP)
	for i, x := range m.previous.camera {
		(*[4]float32)(unsafe.Pointer(&dst[mat4Size]))[i] = float32(x)
	}
	at := shaderMotionPrefix + len(draws)*2*jointHeaderSize
	write := func(data []byte) uint32 {
		if len(data) == 0 {
			return 0
		}
		offset := uint32(at / jointHeaderSize)
		at += copy(dst[at:], data)
		return offset
	}
	var lightOffset uint32
	if m.uploadLights {
		lights := &m.lights[m.previous.lightSlot]
		lightOffset = uint32(at / jointHeaderSize)
		motionLightsPlan.pack(unsafe.Pointer(&dst[at]), unsafe.Pointer(lights))
		at += motionLightsPlan.size
	}
	for i := range draws {
		d := &draws[i]
		h := dst[shaderMotionPrefix+i*2*jointHeaderSize:][:2*jointHeaderSize]
		clear(h)
		binary.NativeEndian.PutUint32(h, write(d.current.record))
		binary.NativeEndian.PutUint32(h[4:], write(d.previous.record))
		binary.NativeEndian.PutUint32(h[8:], write(d.current.joints))
		binary.NativeEndian.PutUint32(h[12:], uint32(len(d.current.joints)/mat4Size))
		binary.NativeEndian.PutUint32(h[16:], write(d.previous.joints))
		binary.NativeEndian.PutUint32(h[20:], lightOffset)
	}
}
