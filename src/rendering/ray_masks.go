package rendering

import (
	"errors"
	"math"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
)

// Capture coverage at upload, before the source image is discarded. The
// raster material tests base alpha at .5. Never retain a second RGBA image.
type rayCoverage struct {
	width, height uint32
	bits          []uint32
}

func rayAlphaMask(w, h int, pixels []byte) *rayCoverage {
	if w <= 0 || h <= 0 || w > len(pixels)/4/h {
		return nil
	}
	n := w * h
	m := &rayCoverage{uint32(w), uint32(h), make([]uint32, (n+31)/32)}
	for i := 0; i < n; i++ {
		m.bits[i>>5] |= uint32(pixels[i*4+3]>>7) << (i & 31)
	}
	return m
}

// Requests have already been clipped and checked by the image upload queue.
// Keep the previous snapshot intact until the next scene capture.
func (m *rayCoverage) updated(requests []stagedImageWrite) *rayCoverage {
	out := m
	for _, request := range requests {
		rect := request.Region
		for y := range int(rect.Height()) {
			for x := range int(rect.Width()) {
				i := (int(rect.Y())+y)*int(m.width) + int(rect.X()) + x
				bit := uint32(1) << (i & 31)
				solid := request.Pixels[4*(y*int(rect.Width())+x)+3] >= 128
				if (out.bits[i>>5]&bit != 0) != solid {
					if out == m {
						out = &rayCoverage{m.width, m.height, slices.Clone(m.bits)}
					}
					out.bits[i>>5] ^= bit
				}
			}
		}
	}
	return out
}

func (s *skySurface) captureUV(verts []Vertex) {
	if len(verts) != len(s.points) {
		return
	}
	s.rayUV = make([]matrix.Vec2, len(verts))
	s.rayFaded = false
	for i := range verts {
		s.rayUV[i] = verts[i].UV0
		s.rayFaded = s.rayFaded || verts[i].Color[3] != 1
	}
}

type rayMaskKey struct {
	surface  *skySurface
	coverage *rayCoverage
}

type rayMaskGroup struct {
	material rayMaterialSource
	group    *DrawInstanceGroup
	key      rayMaskKey
	field    *StaticInstances
	uv       *matrix.Vec2
	opacity  int
}

func rayMaskActive(item DrawInstance, opacity int) bool {
	b := item.Base()
	if !b.isActive() || b.destroyed || item.SkinningHeader() != nil {
		return false
	}
	if opacity == 0 {
		return true
	}
	d, ok := item.(*PropertyDrawInstance)
	if !ok {
		return false
	}
	d.refresh(d.source.current.Load())
	return d.words(opacity - 1)[0] == math.Float32bits(1)
}

type rayMasks struct {
	groups, cached []rayMaskGroup
	static         []rayInstance
	eye            matrix.Vec3
	scale, reach   matrix.Float
	count          int
	words          []uint32
	offsets        map[rayMaskKey]uint32
	triangles      map[*skySurface]uint32
	images         map[*rayCoverage]uint32
	buffers        [maxFramesInFlight]*geometryBlock
	dirty          [maxFramesInFlight]bool
}

// Reserve all headers first so the 24-bit instance custom index does not
// constrain the size of the texel data. Shared atlases and meshes appear once.
func (m *rayMasks) reserve() {
	m.offsets = make(map[rayMaskKey]uint32)
	m.triangles = make(map[*skySurface]uint32)
	m.images = make(map[*rayCoverage]uint32)
	m.words = append(m.words[:0], 0)
	for _, g := range m.groups {
		if _, ok := m.offsets[g.key]; ok {
			continue
		}
		m.offsets[g.key] = uint32(len(m.words))
		m.words = append(m.words, 0, 0, 0, 0, 0)
	}
}

// Pack a field only when a placement actually enters the ray scene. Large
// levels can contain many distant prototypes and inactive detail bands.
func (m *rayMasks) pack(key rayMaskKey) uint32 {
	s, c := key.surface, key.coverage
	i := m.offsets[key]
	if m.words[i] != 0 {
		return i
	}
	if m.triangles[s] == 0 {
		m.triangles[s] = uint32(len(m.words))
		m.words = slices.Grow(m.words, 2*len(s.indices))
		for _, idx := range s.indices {
			uv := s.rayUV[idx]
			m.words = append(m.words, math.Float32bits(float32(uv[0])), math.Float32bits(float32(uv[1])))
		}
	}
	if m.images[c] == 0 {
		m.images[c] = uint32(len(m.words))
		m.words = append(m.words, c.bits...)
	}
	m.words[i], m.words[i+1] = m.triangles[s], uint32(len(s.indices)/3)
	m.words[i+2], m.words[i+3], m.words[i+4] = m.images[c], c.width, c.height
	for i := range m.dirty {
		m.dirty[i] = true
	}
	return i
}

func (m *rayMasks) add(group *DrawInstanceGroup, shadeHits bool) {
	mesh, mat := group.Mesh, group.MaterialInstance
	if group.destroyed || group.shadowCaster || group.spriteBatch || mesh == nil || mesh.dynamic || mesh.sky == nil ||
		len(mesh.sky.rayUV) == 0 || len(mesh.sky.indices) != int(mesh.MeshId.indexCount) || mat == nil || mat.Shader == nil {
		return
	}
	slot, opacity := 0, 0
	s := &mat.Shader.data
	if s.modules != nil && s.modules.ray != nil {
		mask := s.modules.ray.Mask
		if mask == nil || mask.Vertex && mesh.sky.rayFaded {
			return
		}
		slot, opacity = mask.Texture-1, mask.Scale
	} else if s.Fragment != "pbr_masked.frag.spv" || s.Vertex != "pbr.vert.spv" {
		return
	}
	if slot < 0 || slot >= len(mat.Textures) || mat.Textures[slot] == nil || mat.Textures[slot].rayMask == nil {
		return
	}
	field := group.static
	if field != nil && (field.index == nil || field.firstIndex != 0) {
		return
	}
	for _, item := range group.Instances {
		if rayMaskActive(item, opacity) {
			g := rayMaskGroup{group: group, key: rayMaskKey{mesh.sky, mat.Textures[slot].rayMask}, field: field, uv: &mesh.sky.rayUV[0], opacity: opacity}
			if shadeHits && field != nil {
				g.material = raySource(mat, item)
			}
			m.groups = append(m.groups, g)
			return
		}
	}
}

func appendMaskedRay(dst []rayInstance, mesh *Mesh, model matrix.Mat4, offset uint32) []rayInstance {
	n := len(dst)
	dst = appendRay(dst, mesh, model)
	if len(dst) > n {
		dst[n].mask = offset
	}
	return dst
}

func (r *rayRenderer) captureFoliage(d *Drawings, view *RenderViewFrame, p *geometryProjection) {
	m := &r.masks
	clear(m.groups)
	m.groups = m.groups[:0]
	for i := range d.renderPassGroups {
		pass := &d.renderPassGroups[i]
		if pass.renderPass.construction.Name != "opaque" || !pass.activeForView(view) {
			continue
		}
		for j := range pass.draws {
			groups := pass.draws[j].instanceGroups
			for k := range groups {
				if groups[k].MatchesLayer(view.LayerMask()) && !groups[k].MatchesLayer(RenderLayerEditor) {
					m.add(&groups[k], r.shadeHits)
				}
			}
		}
	}
	// Limit dense card fields independently of large, opaque receivers.
	reach := min(r.settings.MaxDistance, 12)
	changed := !slices.Equal(m.groups, m.cached)
	if changed {
		clear(m.cached)
		m.cached = append(m.cached[:0], m.groups...)
		m.reserve()
	}
	if changed || m.eye != p.eye || m.scale != p.pixelScale || m.reach != reach {
		m.eye, m.scale, m.reach = p.eye, p.pixelScale, reach
		clear(m.static)
		m.static = m.static[:0]
		for _, g := range m.groups {
			f := g.field
			if f == nil {
				continue
			}
			var offset uint32
			band := scene_visibility.DetailBand{Eye: p.eye, PixelScale: p.pixelScale, MinPixels: f.minPixels, MaxPixels: f.maxPixels}
			f.index.VisitNearby(band, reach, func(id uint32) {
				if offset == 0 {
					offset = m.pack(g.key)
				}
				n := len(m.static)
				m.static = appendMaskedRay(m.static, f.mesh, f.models[id], offset)
				if r.shadeHits && len(m.static) > n {
					m.static[n].material = g.material
				}
			})
		}
	}
	start := len(r.instances)
	r.instances = append(r.instances, m.static...)
	for _, g := range m.groups {
		if g.field != nil {
			continue
		}
		for _, item := range g.group.Instances {
			if !rayMaskActive(item, g.opacity) {
				continue
			}
			b := item.Base()
			delta := b.aabb.Center.Subtract(p.eye)
			if matrix.Abs(delta[0]) <= reach+b.aabb.Extent[0] && matrix.Abs(delta[1]) <= reach+b.aabb.Extent[1] && matrix.Abs(delta[2]) <= reach+b.aabb.Extent[2] {
				n := len(r.instances)
				r.instances = appendMaskedRay(r.instances, g.group.Mesh, b.model, m.pack(g.key))
				if r.shadeHits && len(r.instances) > n {
					r.instances[n].material = raySource(g.group.MaterialInstance, item)
				}
			}
		}
	}
	m.count = len(r.instances) - start
}

// Only mutate the fence-cleared slot. Opaque-only scenes bind a single
// dummy word and never read it.
func (m *rayMasks) upload(g *GPUDevice, slot int) error {
	size := max(1, len(m.words)) * 4
	if uint64(size) > uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) {
		return errors.New("ray mask atlas exceeds storage buffer range")
	}
	b := m.buffers[slot]
	if b == nil || b.capacity < size {
		if b != nil {
			b.destroy(g)
		}
		b = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		m.buffers[slot] = b
		if b == nil {
			return errors.New("could not allocate ray mask atlas")
		}
		m.dirty[slot] = true
	}
	if m.dirty[slot] {
		copy(unsafe.Slice((*uint32)(unsafe.Pointer(&b.mapped[0])), size/4), m.words)
		m.dirty[slot] = false
	}
	return nil
}

func (r *rayRenderer) maskBuffer(slot int) vk.DescriptorBufferInfo {
	b := r.masks.buffers[slot]
	return bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(b.capacity))
}

func (m *rayMasks) destroy(g *GPUDevice) {
	for _, b := range m.buffers {
		if b != nil {
			b.destroy(g)
		}
	}
	*m = rayMasks{}
}
