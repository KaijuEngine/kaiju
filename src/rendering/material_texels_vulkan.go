// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"encoding/binary"
	"log/slog"
	"sync"
	"sync/atomic"
	"unsafe"
	"weak"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
	vk "kaijuengine.com/rendering/vulkan"
)

const (
	materialTexelLimit  = 2 << 20
	materialTexelSlots  = 4
	materialHeaderBytes = materialTexelSlots * 16
	maxMaterialImages   = 4096
)

// MaterialTexelStats counts selected sources during descriptor preparation,
// including descriptor cache hits. These are not shader invocation counts.
// GPUBytes includes alignment and the inactive header. CapturedBytes is
// the subset holding currently eligible original RGBA8 arrays.
type MaterialTexelStats struct {
	Enabled                                                        bool
	GPUBytes, Images, CapturedBytes, Headers                       int
	ActiveGroups, ActiveSlots, ImageSlots, Invalidations, Rejected uint64
}

type materialRegion struct{ start, width, height int }
type materialHeader [materialTexelSlots]materialRegion
type materialImage struct {
	region     materialRegion
	source     weak.Pointer[Texture]
	view       gpu_types.ImageView
	sampler    gpu_types.Sampler
	generation uint64
	invalid    bool
}

// SetupCaches uploads the shared shadow placeholder before a game can opt
// in. Preserve only this upload's actual bytes until it is used or edited.
// Never reconstruct it from a key, a reduced tile or a later asset read.
type initialMaterialUpload struct {
	source               weak.Pointer[Texture]
	id                   TextureId
	generation, revision uint64
	pixels               []byte
}

// The mapped block is immutable while in use. The first eighth contains
// aligned group headers, with zero reserved for ordinary image sampling.
// Separate uploads always occupy separate ranges, even for identical colors.
// A retired image releases its range and dependent headers only after the
// image itself can safely be destroyed. No frame-local rewrites are needed.
type materialTexelPool struct {
	enabled                    atomic.Bool
	revision                   atomic.Uint64
	mu                         sync.Mutex
	stats                      MaterialTexelStats
	initial                    *initialMaterialUpload
	zero, block                *geometryBlock
	alignment, next, headerEnd int
	freeHeaders                []int
	headers                    map[materialHeader]int
	images                     map[gpu_types.Image]materialImage
}

// EnableMaterialTexels opts into a bounded Vulkan material experiment.
// Call before uploading textures. A write permanently returns that image
// generation to ordinary filtering. A full reload can qualify again.
func (g *GPUDevice) EnableMaterialTexels() {
	g.LogicalDevice.materialTexels.enabled.Store(true)
}

func (g *GPUDevice) MaterialTexelStats() MaterialTexelStats {
	p := &g.LogicalDevice.materialTexels
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.stats
	s.Enabled = p.enabled.Load()
	s.Headers = len(p.headers)
	return s
}

// MaterialTexelActive reports mirror eligibility for the current upload.
// Individual draws can still fall back if no group header is available.
func (g *GPUDevice) MaterialTexelActive(t *Texture) bool {
	p := &g.LogicalDevice.materialTexels
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.region(t).start != 0
}

func (p *materialTexelPool) region(t *Texture) materialRegion {
	if !textureDescriptorReady(t) {
		return materialRegion{}
	}
	m, ok := p.images[t.Image]
	if !ok || m.invalid || m.source.Value() != t || m.generation != t.uploadGeneration ||
		m.view != t.View || m.sampler != t.Sampler || t.Layout != gpu_types.ImageLayoutShaderReadOnlyOptimal ||
		m.region.width != t.TextureId.Width || m.region.height != t.TextureId.Height ||
		t.Format != gpu_types.FormatR8g8b8a8Unorm || t.LayerCount != 1 {
		return materialRegion{}
	}
	return m.region
}

func (p *materialTexelPool) allocate(g *GPUDevice, size int) *geometryBlock {
	remaining := materialTexelLimit - p.stats.GPUBytes
	if size < materialHeaderBytes || size > remaining || uint32(size) > g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange {
		return nil
	}
	buffer, mem, err := g.createBufferLimited(uintptr(size), gpu_types.BufferUsageStorageBufferBit,
		gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit, vk.DeviceSize(remaining))
	if err != nil {
		slog.Warn("material texel buffer unavailable", "error", err)
		return nil
	}
	b := &geometryBlock{capacity: size, buffer: buffer, memory: mem}
	var ptr unsafe.Pointer
	if err = g.MapMemory(mem, 0, uintptr(size), 0, &ptr); err != nil {
		b.destroy(g)
		return nil
	}
	b.mapped = unsafe.Slice((*byte)(ptr), size)
	clear(b.mapped) // the descriptor range includes alignment gaps and free storage
	var req vk.MemoryRequirements
	vk.GetBufferMemoryRequirements(vk.Device(g.LogicalDevice.Handle), vk.Buffer(buffer.Handle), &req)
	p.stats.GPUBytes += int(req.Size)
	if surfacePeakEnabled {
		surfacePeakShared(g, mem, uint64(req.Size), "mirror")
	}
	return b
}

func (p *materialTexelPool) initBlock(b *geometryBlock, align int) {
	p.block = b
	p.alignment = max(materialHeaderBytes, align)
	p.next = p.alignment
	p.headerEnd = b.capacity / 8
	b.free = []geometrySpan{{p.headerEnd, b.capacity - p.headerEnd}}
	p.images = make(map[gpu_types.Image]materialImage)
	p.headers = make(map[materialHeader]int)
}

// Only setupTextureImpl's regular repeat samplers qualify. Check the full
// original bytes, never a reduced ray tile or an authored material name.
func materialTexelInput(data *textures.TextureData, id TextureId) bool {
	if data == nil || data.Dimensions != textures.TextureDimensions2 ||
		data.InternalFormat != textures.TextureInputTypeRgba8 || data.Type != textures.TextureMemTypeUnsignedByte ||
		data.Format != textures.TextureColorFormatRgbaUnorm || id.Format != gpu_types.FormatR8g8b8a8Unorm ||
		id.LayerCount != 1 || id.Samples != gpu_types.SampleCount1Bit || id.MipLevels == 0 ||
		id.Layout != gpu_types.ImageLayoutShaderReadOnlyOptimal || !id.Image.IsValid() || !id.View.IsValid() || !id.Sampler.IsValid() ||
		id.Width <= 0 || id.Height <= 0 || data.Width != id.Width || data.Height != id.Height {
		return false
	}
	b := data.Mem
	return len(b)%4 == 0 && len(b)/4%id.Width == 0 && len(b)/4/id.Width == id.Height &&
		bytes.Equal(b[4:], b[:len(b)-4])
}

func (g *GPUDevice) captureMaterialTexels(t *Texture, data *textures.TextureData, id TextureId) {
	p := &g.LogicalDevice.materialTexels
	if t == nil || (!p.enabled.Load() && t != g.Painter.fallbackShadowMap) || !materialTexelInput(data, id) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.enabled.Load() {
		if t == g.Painter.fallbackShadowMap && len(data.Mem) <= materialTexelLimit {
			// The upload is still private. adopt advances contentRevision once.
			p.initial = &initialMaterialUpload{weak.Make(t), id, t.uploadGeneration, t.contentRevision + 1, bytes.Clone(data.Mem)}
		}
		return
	}
	p.capture(g, t, id, data.Mem)
}

func (p *materialTexelPool) activateInitial(g *GPUDevice) {
	if p.initial == nil || !p.enabled.Load() {
		return
	}
	i := p.initial
	p.initial = nil
	t := i.source.Value()
	if t == nil || t != g.Painter.fallbackShadowMap || t.owner.Value() != g || t.uploadGeneration != i.generation ||
		t.contentRevision != i.revision || t.TextureId != i.id {
		return
	}
	p.capture(g, t, i.id, i.pixels)
}

func (p *materialTexelPool) capture(g *GPUDevice, t *Texture, id TextureId, pixels []byte) {
	if p.block == nil {
		limits := g.PhysicalDevice.Properties.Limits
		align := limits.MinStorageBufferOffsetAlignment
		size := min(uint32(materialTexelLimit-p.stats.GPUBytes), limits.MaxStorageBufferRange) &^ 4095
		if align > 0 && align&(align-1) == 0 && align < uintptr(size/8) && len(pixels) <= int(size-size/8) {
			if b := p.allocate(g, int(size)); b != nil {
				p.initBlock(b, int(align))
			}
		}
	}
	if !p.store(t, id, pixels) {
		p.stats.Rejected++
	}
}

func (p *materialTexelPool) store(t *Texture, id TextureId, pixels []byte) bool {
	if _, used := p.images[id.Image]; used || p.block == nil || len(p.images) >= maxMaterialImages {
		return false
	}
	at, ok := p.block.allocate(len(pixels))
	if !ok {
		return false
	}
	p.revision.Add(1)
	copy(p.block.mapped[at:], pixels)
	p.images[id.Image] = materialImage{region: materialRegion{at, id.Width, id.Height}, source: weak.Make(t), view: id.View, sampler: id.Sampler, generation: t.uploadGeneration}
	p.stats.Images++
	p.stats.CapturedBytes += len(pixels)
	return true
}

func (p *materialTexelPool) invalidate(image gpu_types.Image) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.initial != nil && p.initial.id.Image == image {
		p.initial = nil
	}
	if m, ok := p.images[image]; ok && !m.invalid {
		m.invalid = true
		p.images[image] = m
		p.stats.Images--
		p.stats.CapturedBytes -= 4 * m.region.width * m.region.height
		p.stats.Invalidations++
	}
}

// Called before Vulkan can reuse the handle. A failed or superseded
// batched upload follows the same release path as a published texture.
func (p *materialTexelPool) forget(image gpu_types.Image) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.initial != nil && p.initial.id.Image == image {
		p.initial = nil
	}
	m, ok := p.images[image]
	if !ok {
		return
	}
	size := 4 * m.region.width * m.region.height
	if !m.invalid {
		p.stats.Images--
		p.stats.CapturedBytes -= size
	}
	for h, at := range p.headers {
		for _, r := range h {
			if r == m.region {
				delete(p.headers, h)
				p.freeHeaders = append(p.freeHeaders, at)
				break
			}
		}
	}
	delete(p.images, image)
	p.block.release(m.region.start, size)
}

func (p *materialTexelPool) destroy(g *GPUDevice) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, b := range []*geometryBlock{p.block, p.zero} {
		if b != nil {
			b.destroy(g)
		}
	}
	p.block, p.zero = nil, nil
	p.initial = nil
	p.images, p.headers, p.freeHeaders = nil, nil, nil
	p.stats = MaterialTexelStats{}
	p.enabled.Store(false)
}

func (p *materialTexelPool) header(h materialHeader) int {
	if at, ok := p.headers[h]; ok {
		return at
	}
	var at int
	if n := len(p.freeHeaders); n > 0 {
		at = p.freeHeaders[n-1]
		p.freeHeaders = p.freeHeaders[:n-1]
	} else {
		if p.next > p.headerEnd-materialHeaderBytes {
			return 0
		}
		at = p.next
		p.next += p.alignment
	}
	p.revision.Add(1)
	dst := p.block.mapped[at : at+materialHeaderBytes]
	clear(dst)
	for slot, r := range h {
		if r.start == 0 {
			continue
		}
		row := dst[slot*16:]
		binary.LittleEndian.PutUint32(row, uint32((r.start-at)/4))
		binary.LittleEndian.PutUint32(row[4:], uint32(r.width))
		binary.LittleEndian.PutUint32(row[8:], uint32(r.height))
	}
	p.headers[h] = at
	return at
}

func addMaterialTexelSignature(s *DescriptorWriteSignature, info vk.DescriptorBufferInfo) {
	s.AddUint64(materialTexelsBinding)
	s.AddPointer(unsafe.Pointer(info.Buffer))
	s.AddUint64(uint64(info.Offset))
	s.AddUint64(uint64(info.Range))
}

func (g *GPUDevice) materialTexelDescriptor(inputs []*Texture, bound []gpu_types.DescriptorImageInfo) (vk.DescriptorBufferInfo, bool) {
	p := &g.LogicalDevice.materialTexels
	p.mu.Lock()
	defer p.mu.Unlock()
	p.activateInitial(g)
	b := p.block
	if b == nil {
		if p.zero == nil {
			p.zero = p.allocate(g, materialHeaderBytes)
		}
		b = p.zero
		if b == nil {
			return vk.DescriptorBufferInfo{}, false
		}
	}
	var h materialHeader
	active := 0
	if p.block != nil {
		for i := range min(len(inputs), len(bound), len(h)) {
			t := inputs[i]
			r := p.region(t)
			if r.start != 0 && bound[i].ImageView == t.View && bound[i].Sampler == t.Sampler && bound[i].ImageLayout == t.Layout {
				h[i] = r
				active++
			}
		}
	}
	offset, size := 0, materialHeaderBytes
	if active > 0 {
		offset = p.header(h)
		if offset > 0 {
			size = b.capacity - offset
			p.stats.ActiveGroups++
			p.stats.ActiveSlots += uint64(active)
		} else {
			active = 0
			p.stats.Rejected++
		}
	}
	p.stats.ImageSlots += uint64(len(bound) - active)
	info := bufferInfo(vk.Buffer(b.buffer.Handle), vk.DeviceSize(size))
	info.Offset = vk.DeviceSize(offset)
	return info, true
}
