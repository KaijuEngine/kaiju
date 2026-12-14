package rendering

import (
	"fmt"
	"os"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/scene_visibility"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// One immutable placement stream per prototype and device, independent of
// material, detail band, camera, cascade and swapchain slot. The host mapping
// is also a valid read-only SSBO for first use during a cold cut.
type staticPageSource struct {
	caster      staticCasterTest
	batch       scene_visibility.CellBatch
	host, local *geometryBlock
	refs        int
	loaded      []bool
	bytes       int
	copies      []vk.BufferCopy
	// Immutable vertex descriptors are shared by every view of this source.
	sets [maxFramesInFlight]gpu_types.DescriptorSet
	pool gpu_types.DescriptorPool
}

type staticPageCache struct {
	arena          staticArena
	transfers      staticPageTransfers
	tried          bool
	shader         *Shader
	compactShader  *Shader
	disableSharing bool
	receiverSides  bool
	sources        map[*uint32]*staticPageSource
	stats          StaticPageStats
	pending        []*staticPageSource
}

// Transfers are independent within each phase. Each view owns disjoint
// header and output slices, even when a follower reads its leader's count.
// Group by arena pair so a frame records one command per pair, rather than
// one command per section. Keep scratch capacity across passes and frames.
type staticPageTransfers []staticPageTransfer

type staticPageTransfer struct {
	src, dst *geometryBlock
	regions  []vk.BufferCopy
}

func (t *staticPageTransfers) add(src, dst *geometryBlock, region vk.BufferCopy) {
	for i := range *t {
		b := &(*t)[i]
		if b.src == src && b.dst == dst {
			b.regions = append(b.regions, region)
			return
		}
	}
	i := len(*t)
	if i == cap(*t) {
		*t = append(*t, staticPageTransfer{})
	} else {
		*t = (*t)[:i+1]
	}
	b := &(*t)[i]
	b.src, b.dst = src, dst
	b.regions = append(b.regions[:0], region)
}

func (t *staticPageTransfers) record(cmd vk.CommandBuffer) {
	for i := range *t {
		b := &(*t)[i]
		vk.CmdCopyBuffer(cmd, vk.Buffer(b.src.buffer.Handle), vk.Buffer(b.dst.buffer.Handle), uint32(len(b.regions)), &b.regions[0])
		b.src, b.dst = nil, nil
	}
	*t = (*t)[:0]
}

func (t *staticPageTransfers) header(f *staticInstanceFrame) {
	// The leaf list stays resident between selection changes. Use the
	// ordinary-memory template to avoid reading write-combined headers.
	ch := f.chunk
	w := ch.template.Words
	end := w[1]
	if ch.latest == nil || f.relist {
		end = w[2] + w[0]
	}
	t.add(f.block, ch.resident, vk.BufferCopy{
		SrcOffset: f.header.offset, DstOffset: ch.output.offset, Size: vk.DeviceSize(end) * 4,
	})
}

func (t *staticPageTransfers) counts(f *staticInstanceFrame) {
	// Copy instanceCount through the adjacent rejection counter. The
	// index count and material tail remain private to each section.
	at := vk.DeviceSize(f.chunk.template.CommandOffset(0)+1) * 4
	for dst := f; dst != nil; {
		t.add(f.chunk.resident, dst.block, vk.BufferCopy{
			SrcOffset: f.chunk.output.offset + at, DstOffset: dst.header.offset + at, Size: 20,
		})
		dst, dst.follower = dst.follower, nil
	}
}

type staticPageView struct {
	src      *staticPageSource
	list     *staticLeafList
	version  uint64
	capacity int
	retry    bool
	compact  bool
}

func (c *staticPageCache) init(g *GPUDevice) {
	if c.tried || g.static.shader == nil {
		return
	}
	c.tried = true
	c.disableSharing = os.Getenv("KAIJU_STATIC_SHARE") == "0"
	c.receiverSides = os.Getenv("KAIJU_SHADOW_RECEIVER_SIDES") == "1"
	c.shader = loadPageShader(g, "scene_cells_paged")
	if c.shader != nil {
		c.sources = make(map[*uint32]*staticPageSource)
		if os.Getenv("KAIJU_STATIC_IDS") != "0" {
			c.compactShader = loadPageShader(g, "scene_cells_ids")
			if c.compactShader != nil {
				g.static.casters.init(g)
			}
		}
	}
}

func loadPageShader(g *GPUDevice, path string) *Shader {
	db := g.Painter.caches.AssetDatabase()
	if g.static.hiz {
		path += "_hiz"
	}
	path += ".comp.spv"
	if !db.Exists(path) {
		return nil
	}
	var layouts []ShaderLayout
	for _, i := range []int{0, 1, 2, 3} {
		if i == 2 && !g.static.hiz {
			continue
		}
		layouts = append(layouts, ShaderLayout{Binding: i, Type: "StorageBuffer", Count: 1, Source: "buffer"})
	}
	shader := NewShader(ShaderDataCompiled{Name: "Paged static visibility", Compute: path, LayoutGroups: []ShaderLayoutGroup{{Type: "Compute", Layouts: layouts}}})
	if g.static.hiz {
		shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{
			Size: uint32(unsafe.Sizeof(staticDepthPush{})), StageFlags: gpu_enums.ShaderStageComputeBit,
		}}
	}
	if g.CreateShader(shader, db) == nil {
		return shader
	}
	return nil
}

func (g *GPUDevice) pagedLayout(shader *Shader) gpu_types.DescriptorSetLayout {
	id := &shader.RenderId
	if g.static.pages.compactShader == nil || !id.pagedPipeline.IsValid() ||
		(id.maskedDepthPipeline.IsValid() && !id.pagedDepthPipeline.IsValid()) ||
		(id.maskedShadingPipeline.IsValid() && !id.pagedShadingPipeline.IsValid()) {
		return gpu_types.DescriptorSetLayout{}
	}
	return id.pagedSetLayout
}

func (p *staticPageSource) bindModels(g *GPUDevice, layout gpu_types.DescriptorSetLayout) error {
	if p.sets[0].IsValid() {
		return nil
	}
	sets, pool, err := g.createDescriptorSet(layout, 0)
	if err != nil {
		return err
	}
	p.sets, p.pool = sets, pool
	// Both sources stay immutable after a leaf's upload. One set can be
	// bound by all in-flight frames, even while other leaves are promoted.
	for i, block := range [2]*geometryBlock{p.local, p.host} {
		info := bufferInfo(vk.Buffer(block.buffer.Handle), vk.DeviceSize(len(p.batch.Words))*4)
		write := prepareSetWriteBuffer(vk.DescriptorSet(sets[0].Handle), []vk.DescriptorBufferInfo{info}, uint32(i), vulkan_const.DescriptorTypeStorageBuffer)
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
	}
	return nil
}

func (c *staticPageCache) acquire(g *GPUDevice, b scene_visibility.CellBatch) (*staticPageSource, error) {
	key := &b.Words[0]
	if p := c.sources[key]; p != nil {
		p.refs++
		return p, nil
	}
	size := len(b.Words) * 4
	p := &staticPageSource{batch: b, refs: 1, loaded: make([]bool, b.Words[0])}
	p.host = newGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferSrcBit)
	if p.host == nil {
		return nil, fmt.Errorf("cannot map %d bytes of static placements", size)
	}
	copy(unsafe.Slice((*uint32)(unsafe.Pointer(&p.host.mapped[0])), len(b.Words)), b.Words)
	p.local = allocateGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyDeviceLocalBit)
	if p.local == nil {
		p.host.destroy(g)
		return nil, fmt.Errorf("cannot allocate %d bytes of static placements", size)
	}
	c.sources[key] = p
	return p, nil
}

func (p *staticPageSource) release(ld *GPULogicalDevice) {
	p.refs--
	if p.refs != 0 {
		return
	}
	c := &ld.bufferTrash.device.static.pages
	delete(c.sources, &p.batch.Words[0])
	c.stats.ResidentBytes -= p.bytes
	if p.sets[0].IsValid() {
		ld.bufferTrash.Add(bufferTrash{delay: maxFramesInFlight, pool: p.pool, sets: p.sets})
	}
	ld.retireGeometryBlock(p.host)
	ld.retireGeometryBlock(p.local)
}

// Batches are packed in leaf order. A run needs three disjoint DMA regions:
// cell records, bounds and model matrices. The remap and masks are CPU-only.
func (p *staticPageSource) queue(first, end uint32) {
	w := p.batch.Words
	start := first * placementsPerLeaf
	count := min(end*placementsPerLeaf, w[6]) - start
	region := func(at, n uint32) {
		off := vk.DeviceSize(at) * 4
		p.copies = append(p.copies, vk.BufferCopy{SrcOffset: off, DstOffset: off, Size: vk.DeviceSize(n) * 4})
	}
	region(w[1]+first*10, (end-first)*10)
	region(w[w[1]+first*10], count*6)
	region(w[7]+start*16, count*16)
}

const hostLeaf = uint32(1 << 31)

// Promotion is monotonic over the life of a shared placement source. All
// consumers of a new leaf see its transfer barrier before their first read.
// A cut larger than the remaining budget uses the identical mapped source.
func (c *staticPageCache) selectLeaves(p *staticPageSource, list *staticLeafList, out []uint32) (int, bool) {
	n := 0
	retry := false
	queued := len(p.copies) != 0
	for _, span := range list.spans {
		end := span.First + span.Count
		run := end
		for id := span.First; id < end; id++ {
			leaf := id
			if !p.loaded[id] {
				cost := 4 * (10 + 22*int(min(uint32(placementsPerLeaf), p.batch.PlacementCount()-id*placementsPerLeaf)))
				if c.stats.UploadedBytes+cost <= StaticPageUploadBudget {
					if run == end {
						run = id
					}
					c.stats.UploadedBytes += cost
					c.stats.ResidentBytes += cost
					p.bytes += cost
					p.loaded[id] = true
				} else {
					retry = true
					leaf |= hostLeaf
					c.stats.FallbackLeaves++
				}
			} else if run != end {
				p.queue(run, id)
				run = end
			}
			if leaf&hostLeaf != 0 && run != end {
				p.queue(run, id)
				run = end
			}
			out[n] = leaf
			n++
		}
		if run != end {
			p.queue(run, end)
		}
	}
	if !queued && len(p.copies) > 0 {
		c.pending = append(c.pending, p)
	}
	c.stats.ListBytes += n * 4
	return n, retry
}

func (c *staticPageCache) record(cmd vk.CommandBuffer) {
	for _, p := range c.pending {
		vk.CmdCopyBuffer(cmd, vk.Buffer(p.host.buffer.Handle), vk.Buffer(p.local.buffer.Handle), uint32(len(p.copies)), &p.copies[0])
		p.copies = p.copies[:0]
	}
	clear(c.pending)
	c.pending = c.pending[:0]
}

func (v *staticInstanceView) initPages(g *GPUDevice, s *StaticInstances, stride int, shadow bool, layout gpu_types.DescriptorSetLayout) error {
	c := &g.static.pages
	shader := c.shader
	if layout.IsValid() {
		shader = c.compactShader
	}
	for i, b := range s.packed {
		p, err := c.acquire(g, b)
		if err != nil {
			return err
		}
		list := &s.pages.chunks[i].camera
		if shadow {
			list = &s.pages.chunks[i].shadow
		}
		// Only the header, active leaf IDs and compacted output are per-view.
		w := slices.Clone(b.Words[:b.Words[1]])
		w[2], w[5] = w[1], w[1]
		w[8] = (w[1] + w[0] + 15) &^ 15
		if !v.split {
			w[9], w[10] = uint32(stride), uint32(stride-16)
		}
		b.Words = w
		v.chunks = append(v.chunks, staticInstanceChunk{template: b, pages: &staticPageView{src: p, list: list, compact: layout.IsValid()}})
		ch := &v.chunks[len(v.chunks)-1]
		if layout.IsValid() {
			if err = p.bindModels(g, layout); err != nil {
				return err
			}
		}
		ch.sets, ch.pool, err = g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
		if err != nil {
			return err
		}
	}
	return nil
}

// The header retains the original matrix stride for the shared material
// and alternate shadow planes. Only the output stream changes to IDs.
func (v *staticPageView) outputBytes(w []uint32, capacity int) int {
	stride := int(w[9])
	if v.compact {
		stride = 1
	}
	return (int(w[8]) + capacity*stride) * 4
}

func (ch *staticInstanceChunk) ensurePageHeader(g *GPUDevice, slot int) error {
	f := &ch.frames[slot]
	w := ch.template.Words
	if f.block == nil {
		f.header = g.static.pages.arena.reserve(g, int(w[8])*4, true)
		f.block = f.header.block
		if f.block == nil {
			return fmt.Errorf("cannot allocate paged instance header")
		}
		f.chunk = ch
		f.set = vk.DescriptorSet(ch.sets[slot].Handle)
		f.batch = scene_visibility.CellBatch{GroupsY: 1, Words: unsafe.Slice((*uint32)(unsafe.Pointer(&f.block.mapped[f.header.offset])), int(w[8]))}
		copy(f.batch.Words, w)
		clear(f.batch.Words[f.batch.CommandOffset(0) : f.batch.RejectionOffset(0)+1])
	}
	return nil
}

func (ch *staticInstanceChunk) ensurePages(g *GPUDevice, slot int) error {
	v := ch.pages
	f := &ch.frames[slot]
	w := ch.template.Words
	list := v.list
	if v.capacity < list.count {
		capacity := min(int(v.src.batch.PlacementCount()), max(256, list.count+list.count/8))
		size := v.outputBytes(w, capacity)
		next := g.static.pages.arena.reserve(g, size, false)
		if next.block == nil {
			return fmt.Errorf("cannot grow paged instance stream to %d bytes", size)
		}
		g.static.pages.arena.retire(ch.output)
		ch.output = next
		ch.resident = next.block
		ch.latest = nil
		v.capacity = capacity
		g.static.pages.stats.OutputGrowths++
	}
	if err := ch.ensurePageHeader(g, slot); err != nil {
		return err
	}
	if f.bound != ch.output {
		bind := func(binding uint32, block *geometryBlock, size int) {
			info := bufferInfo(vk.Buffer(block.buffer.Handle), vk.DeviceSize(size))
			if binding == 0 {
				info.Offset = ch.output.offset
			}
			write := prepareSetWriteBuffer(f.set, []vk.DescriptorBufferInfo{info}, binding, vulkan_const.DescriptorTypeStorageBuffer)
			vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 1, &write, 0, nil)
		}
		bind(0, ch.resident, v.outputBytes(w, v.capacity))
		if f.bound.block == nil {
			bind(1, v.src.local, len(v.src.batch.Words)*4)
			bind(3, v.src.host, len(v.src.batch.Words)*4)
		}
		f.bound = ch.output
	}
	f.relist = ch.latest == nil || v.version != list.version || v.retry
	if f.relist {
		n, retry := g.static.pages.selectLeaves(v.src, list, f.batch.Words[w[2]:])
		w[0], w[6] = uint32(n), uint32(list.count)
		v.version, v.retry = list.version, retry
		f.key = staticInstanceKey{}
	}
	f.batch.Words[0], f.batch.Words[6] = w[0], w[6]
	f.batch.GroupsX = w[0]
	return nil
}
