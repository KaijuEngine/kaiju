package rendering

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vg "kaijuengine.com/rendering/virtual_geometry"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

const geometryCommandBytes = 2 << 20
const maxGeometryCommandBytes = 32 << 20
const absentGeometryGroup = ^uint32(0)

type geometryIndirect struct {
	page         *geometryPage
	offset, runs uint32
	countAt      uint32 // zero for a fixed-size draw, otherwise the preceding word
}

type geometryCount struct {
	at, capacity uint32
}

type geometryCommands struct {
	// Demand includes jobs that had to fall back to the CPU. Resize only
	// after the fence, before any command in this slot references the arena.
	demandWords      uint64
	growBytes        int
	growthFailed     bool
	dispatchSet      vk.DescriptorSet
	jobOffset        uint32
	barrier          vk.MemoryBarrier
	block            *geometryBlock
	words            []uint32
	jobs             []uint32
	expected         []geometryCheck
	counts           []geometryCount
	compactExpected  []geometryCheck
	compactActual    []geometryCheck
	feedback         []geometryFeedback
	submitted, bound bool
	depth            depthDescriptor
}

type geometryCheck struct {
	at      uint32
	command [5]uint32
}

type geometryCompute struct {
	shader        *Shader
	tried, verify bool
	compact       bool
	sets          [maxFramesInFlight]gpu_types.DescriptorSet
	frames        [maxFramesInFlight]geometryCommands
	heap          *geometryBlock
	nodes         []uint32
	spans         []hierarchySpan
	pool          gpu_types.DescriptorPool
	outputs       []geometryOutput
	pageRevision  uint64
	verified      uint64
}

func (c *geometryCompute) init(g *GPUDevice) {
	c.tried = true
	c.verify = os.Getenv("KAIJU_VERIFY_GEOMETRY") == "1"
	device := &g.PhysicalDevice
	if !device.Features.MultiDrawIndirect || !device.Features.DrawIndirectFirstInstance ||
		!device.FindGraphicsFamiliy().IsCompute || device.Properties.Limits.MaxStorageBufferRange < hierarchyBytes ||
		device.Properties.Limits.MaxDrawIndirectCount < vg.ClustersPerGroup/2 || g.Painter.caches == nil {
		return
	}
	const path = "virtual_geometry.comp.spv"
	db := g.Painter.caches.AssetDatabase()
	if !db.Exists(path) {
		return
	}
	shader := NewShader(ShaderDataCompiled{Name: "Virtualized Geometry", Compute: path, LayoutGroups: []ShaderLayoutGroup{
		{Type: "Compute", Layouts: []ShaderLayout{{Binding: 0, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 1, Count: 1, Type: "StorageBuffer", Source: "buffer"},
			{Binding: 2, Count: 1, Type: "StorageBuffer", Source: "buffer"}}},
	}})
	shader.pipelineInfo = &ShaderPipelineDataCompiled{PushConstant: ShaderPipelinePushConstantCompiled{Size: 4, StageFlags: gpu_enums.ShaderStageComputeBit}}
	if g.CreateShader(shader, db) != nil {
		return
	}
	sets, pool, err := g.createDescriptorSet(shader.RenderId.descriptorSetLayout, 0)
	if err != nil {
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	c.heap = newGeometryBlock(g, hierarchyBytes, gpu_types.BufferUsageStorageBufferBit)
	if c.heap == nil {
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(pool, validDescriptorSets(sets))
		g.destroyShaderHandleImpl(shader.RenderId)
		return
	}
	c.nodes = unsafe.Slice((*uint32)(unsafe.Pointer(&c.heap.mapped[0])), hierarchyBytes/4)
	c.pool = pool
	c.shader = shader
	c.compact = device.supportsDrawIndirectCount()
	c.sets = sets
}

func (c *geometryCompute) destroy(g *GPUDevice) {
	for i := range c.frames {
		if b := c.frames[i].block; b != nil {
			b.destroy(g)
		}
	}
	if c.shader != nil {
		c.heap.destroy(g)
		gpuBufferTrashReleaser{device: g}.FreeDescriptorSets(c.pool, validDescriptorSets(c.sets))
		g.destroyShaderHandleImpl(c.shader.RenderId)
	}
}

// The previous writer of this slot has completed. Validation reads coherent
// memory only after its fence, without stalling a live frame for readback.
func (c *geometryCompute) beginFrame(frame int, maxStorage uint32) {
	f := &c.frames[frame]
	if f.submitted && c.verify && (len(f.expected) > 0 || len(f.counts) > 0) {
		for _, check := range f.expected {
			got := f.words[check.at : check.at+5]
			if !slices.Equal(check.command[:], got) {
				panic(fmt.Sprintf("Virtualized Geometry indirect command at %d: got %v, expected %v", check.at, got, check.command))
			}
		}
		f.verifyCompact()
		c.verified++
	}
	f.bound, f.submitted = false, false
	f.expected = f.expected[:0]
	f.compactExpected = f.compactExpected[:0]
	f.counts = f.counts[:0]
	f.words = f.words[:0]
	f.jobs = f.jobs[:0]
	f.planCapacity(maxStorage)
}

// Workgroups can append in any order. Compare complete command multisets,
// including the block that owns the indices, after the frame fence.
func (f *geometryCommands) verifyCompact() {
	f.compactActual = f.compactActual[:0]
	for _, block := range f.counts {
		n := f.words[block.at]
		if n > block.capacity {
			panic(fmt.Sprintf("Virtualized Geometry command count %d exceeds capacity %d", n, block.capacity))
		}
		for i := range n {
			start := block.at + 1 + i*5
			f.compactActual = append(f.compactActual, geometryCheck{block.at, [5]uint32(f.words[start : start+5])})
		}
	}
	if len(f.compactActual) != len(f.compactExpected) {
		panic(fmt.Sprintf("Virtualized Geometry compact commands GPU %d, CPU %d", len(f.compactActual), len(f.compactExpected)))
	}
	compare := func(a, b geometryCheck) int {
		if n := cmp.Compare(a.at, b.at); n != 0 {
			return n
		}
		return slices.Compare(a.command[:], b.command[:])
	}
	slices.SortFunc(f.compactActual, compare)
	slices.SortFunc(f.compactExpected, compare)
	for i, got := range f.compactActual {
		if got != f.compactExpected[i] {
			panic(fmt.Sprintf("Virtualized Geometry compact command %d: got %v, expected %v", i, got, f.compactExpected[i]))
		}
	}
}

func (f *geometryCommands) planCapacity(maxStorage uint32) {
	limit := int(min(maxStorage, uint32(maxGeometryCommandBytes)))
	target := max(geometryCommandBytes, cap(f.words)*4)
	for !f.growthFailed && target < limit && f.demandWords > uint64(target/4) {
		target = min(target*2, limit)
	}
	f.growBytes = target
	f.demandWords = 0
}

func (c *geometryCompute) ensureFrame(g *GPUDevice) *geometryCommands {
	if !c.tried {
		c.init(g)
	}
	idx := g.Painter.currentFrame
	if c.shader == nil || !c.sets[idx].IsValid() {
		return nil
	}
	f := &c.frames[idx]
	if f.block == nil || f.growBytes > 4*cap(f.words) {
		size := max(geometryCommandBytes, f.growBytes)
		f.growBytes = 0
		next := newGeometryBlock(g, size, gpu_types.BufferUsageStorageBufferBit|gpu_types.BufferUsageIndirectBufferBit)
		if next == nil {
			if f.block != nil {
				f.growthFailed = true
				return f
			}
			return nil
		}
		if f.block != nil {
			f.block.destroy(g)
		}
		f.block = next
		f.words = unsafe.Slice((*uint32)(unsafe.Pointer(&f.block.mapped[0])), size/4)[:0]
		info := bufferInfo(vk.Buffer(f.block.buffer.Handle), vk.DeviceSize(size))
		write := prepareSetWriteBuffer(vk.DescriptorSet(c.sets[idx].Handle), []vk.DescriptorBufferInfo{info}, 0, vulkan_const.DescriptorTypeStorageBuffer)
		hierarchy := bufferInfo(vk.Buffer(c.heap.buffer.Handle), hierarchyBytes)
		writes := [2]vk.WriteDescriptorSet{write, prepareSetWriteBuffer(vk.DescriptorSet(c.sets[idx].Handle), []vk.DescriptorBufferInfo{hierarchy}, 1, vulkan_const.DescriptorTypeStorageBuffer)}
		vk.UpdateDescriptorSets(vk.Device(g.LogicalDevice.Handle), 2, &writes[0], 0, nil)
	}
	return f
}

func (c *geometryCompute) prepare(g *GPUDevice, s *geometryDrawState, a *virtualMesh, p geometryProjection, view RenderViewFrame, shadow bool) bool {
	pool := &g.geometry
	// Repeated root-only placements can use direct hardware instancing.
	if len(s.models) == 0 || (len(s.models) > 1 && a.h.Groups[len(a.h.Groups)-1].Depth == 0) {
		return false
	}
	if pool.deviceLocalBytes != pool.allocated && a.hasMappedDetail() {
		return false
	}
	f := c.ensureFrame(g)
	if f == nil || !c.cacheHierarchy(a) {
		return false
	}
	history := g.depthHistory(view)
	if !f.bound {
		// Never update descriptors after a dispatch was recorded for this slot.
		buffer, size := c.heap.buffer, hierarchyBytes
		if depth := g.depthBinding(); depth != nil {
			buffer, size = depth.block.buffer, depth.bytes
		}
		f.depth.bind(g, vk.DescriptorSet(c.sets[g.Painter.currentFrame].Handle), buffer, size)
		f.bound = true
	}
	// Camera depth cannot reject casters in a light's projection. Keep
	// binding 2 valid for later camera dispatches in the same frame.
	if shadow || (history != nil && f.depth.info[0].Buffer != vk.Buffer(history.block.buffer.Handle)) {
		history = nil
	}
	s.selectionFrame = pool.frame
	var reference GeometryStats
	if c.verify {
		s.reference = true
		s.history = history
		reference = s.selectRanges(pool, a, p, GeometryShaded, true)
		s.reference = false
		s.history = nil
		s.culled = false
	}
	if !c.pack(f, s, a, p, pool.settings.PixelError, g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount, history) {
		g.passes.geometry.ArenaFallbacks++
		return false
	}
	if c.verify {
		f.feedback[len(f.feedback)-1].expected = feedbackCounts(reference)
	}
	return true
}

// Host-visible fallback pages require immediate CPU lifetime tracking
// before a later frame can overwrite them. Restrict that fallback to the
// meshes actually using those blocks, even in a mixed residency pool.
func (a *virtualMesh) hasMappedDetail() bool {
	for i := range a.pages {
		if b := a.pages[i].block; b != nil && b.mapped != nil {
			return true
		}
	}
	return false
}

// Every cluster on the finest level has the same refinement decision.
// Represent its contiguous index span once, including in the GPU cut.
func geometryRecordCount(group vg.Group) int {
	if group.Depth == 0 {
		return 1
	}
	return len(group.Clusters)
}

// The GPU evaluates groups in dependency order, but opaque draws can be
// recorded in buffer order. Each binding owns a disjoint output interval.
// Slot zero is reserved for this mesh's pinned roots.
type geometryOutput struct {
	page       *geometryPage
	runs, next uint32
	countAt    uint32
}

func (p *geometryPage) slot() int {
	if p.block == nil {
		return 0
	}
	return p.block.slot + 1
}

func (c *geometryCompute) reserve(page *geometryPage, runs uint32) {
	slot := page.slot()
	if slot >= len(c.outputs) {
		c.outputs = slices.Grow(c.outputs, slot+1-len(c.outputs))[:slot+1]
	}
	o := &c.outputs[slot]
	o.page = page
	o.runs += runs
}

func (c *geometryCompute) layout(s *geometryDrawState, offset, limit, counters uint32) {
	// Leave room for the first detail blocks when only roots are resident.
	if cap(s.indirect) == 0 {
		s.indirect = make([]geometryIndirect, 0, 4)
	}
	for i := range c.outputs {
		o := &c.outputs[i]
		// Each block can have one count and a disjoint maximum-size
		// command span. Retain fixed output if the device requires a split.
		if counters > 0 && o.runs > 0 && o.runs <= limit {
			o.countAt = offset
			offset++
			counters--
		}
		o.next = offset
		for left := o.runs; left > 0; {
			n := min(left, limit)
			s.indirect = append(s.indirect, geometryIndirect{o.page, offset, n, o.countAt})
			offset += n * 5
			left -= n
		}
	}
}

func (c *geometryCompute) take(page *geometryPage, runs uint32) uint32 {
	o := &c.outputs[page.slot()]
	at := o.next
	o.next += 5 * runs
	return at
}

// Shadow cuts have already been resolved on the CPU for the cascade.
// Write indirect records directly into coherent frame storage. No dispatch
// or additional GPU fence is needed for these host writes before submit.
func (c *geometryCompute) shadow(g *GPUDevice, s *geometryDrawState) {
	if len(s.ranges) < 2 {
		return
	}
	f := c.ensureFrame(g)
	if f == nil {
		return
	}
	f.demandWords += uint64(len(s.ranges)) * 5
	if len(s.ranges) > (cap(f.words)-len(f.words)-len(f.jobs))/5 {
		return
	}
	c.packShadow(f, s, g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount)
}

func (c *geometryCompute) packShadow(f *geometryCommands, s *geometryDrawState, limit uint32) {
	for _, r := range s.ranges {
		c.reserve(r.page, 1)
	}
	c.layout(s, uint32(len(f.words)), limit, 0)
	f.words = f.words[:len(f.words)+5*len(s.ranges)]
	for _, r := range s.ranges {
		at := c.take(r.page, 1)
		*(*[5]uint32)(f.words[at:]) = [5]uint32{r.count, r.instances, r.first, 0, r.instance}
	}
	clear(c.outputs)
}

// Page addresses and worst-case command counts are identical across camera
// and cascade jobs until the pool changes. Cache only these inputs. Output
// offsets, feedback, counters and selection storage belong to each job.
type geometryCommandPlan struct {
	owner                        *geometryBlock
	revision                     uint64
	outputWords, resident, bytes int
	pages                        []geometryPageBinding
	blocks                       []geometryOutput
}

type geometryPageBinding struct {
	first, slot, runs uint32
}

func (c *geometryCompute) commandPlan(a *virtualMesh) *geometryCommandPlan {
	plan := &a.commands
	if plan.pages != nil && plan.owner == c.heap && plan.revision == c.pageRevision {
		return plan
	}
	plan.owner, plan.revision = c.heap, c.pageRevision
	plan.outputWords, plan.resident, plan.bytes = 0, 0, 0
	if plan.pages == nil {
		plan.pages = make([]geometryPageBinding, len(a.pages))
		plan.blocks = make([]geometryOutput, 0, min(64, len(a.pages)))
	}
	plan.blocks = plan.blocks[:0]
	for i, group := range a.h.Groups {
		page := &a.pages[i]
		if page.block == nil && !a.h.Root(i) {
			plan.pages[i] = geometryPageBinding{first: absentGeometryGroup}
			continue
		}
		runs := (geometryRecordCount(group) + 1) / 2
		plan.pages[i] = geometryPageBinding{page.first, uint32(page.slot()), uint32(runs)}
		plan.outputWords += 5 * runs
		plan.resident++
		plan.bytes += page.size
		c.reserve(page, uint32(runs))
	}
	for _, o := range c.outputs {
		if o.runs != 0 {
			plan.blocks = append(plan.blocks, o)
		}
	}
	clear(c.outputs)
	return plan
}

func (c *geometryCompute) pack(f *geometryCommands, s *geometryDrawState, a *virtualMesh, p geometryProjection, pixelError matrix.Float, limit uint32, history *depthFrame) bool {
	h := a.h
	stride := geometryHeaderWords + len(h.Groups) // One selection word per group.
	instances := len(s.models)
	plan := c.commandPlan(a)
	outputs := plan.outputWords
	// Share page addresses and feedback across placements. Keep the job
	// directory at the end of the dispatch, including earlier packed meshes.
	required := uint64(geometryGroupWords*len(h.Groups)) + uint64(instances)*uint64(stride+outputs+1)
	f.demandWords += required
	if instances == 0 || required > uint64(cap(f.words)-len(f.words)-len(f.jobs)) {
		return false
	}
	start := len(f.words)
	table := start + stride*instances
	output := table + geometryGroupWords*len(h.Groups)
	// All placements can use one multi-draw per block. The shader advances
	// within each block by its own per-placement command stride.
	for _, block := range plan.blocks {
		c.reserve(block.page, uint32(instances)*block.runs)
	}
	counters := 0
	if c.compact {
		for _, o := range c.outputs {
			if o.runs > 0 && o.runs <= limit {
				counters++
			}
		}
		f.demandWords += uint64(counters)
		// When the arena is nearly full, keep using fixed-length indirect
		// draws rather than falling back to CPU selection for the whole job.
		counters = min(counters, cap(f.words)-len(f.words)-len(f.jobs)-int(required))
	}
	f.words = f.words[:output+outputs*instances+counters]
	// Streaming can put the next detail page in a different block. Budget
	// for one span per group up to the initial 64-block working set, even
	// when only roots are present. Larger or split outputs can still grow.
	if cap(s.indirect) == 0 {
		s.indirect = make([]geometryIndirect, 0, min(64, len(h.Groups)))
	}
	// Keep the fenced count table on geometric capacity boundaries. An
	// extra block in a moving cascade should fit the preceding warmup.
	if counters > cap(f.counts)-len(f.counts) {
		next := make([]geometryCount, len(f.counts), max(64, 2*cap(f.counts), len(f.counts)+counters))
		copy(next, f.counts)
		f.counts = next
	}
	c.layout(s, uint32(output), limit, uint32(counters))
	firstCount := len(f.counts)
	for _, o := range c.outputs {
		if o.countAt != 0 {
			f.words[o.countAt] = 0
			f.counts = append(f.counts, geometryCount{o.countAt, o.runs})
		}
	}
	f.feedback = append(f.feedback, geometryFeedback{mesh: a, state: s, base: uint32(start), instances: instances, firstCount: firstCount, endCount: len(f.counts)})
	for i, page := range plan.pages {
		at := table + i*geometryGroupWords
		f.words[at] = page.first
		f.words[at+3] = 0
		if page.first == absentGeometryGroup {
			continue
		}
		o := &c.outputs[page.slot]
		if o.countAt != 0 {
			f.words[at+1], f.words[at+2] = o.countAt, 0
		} else {
			f.words[at+1], f.words[at+2] = o.next, o.runs/uint32(instances)*5
			o.next += 5 * page.runs
		}
	}
	clear(c.outputs)
	s.indirectPages = plan.resident * len(s.models)
	s.gpuStats.ResidentPages = plan.resident
	s.gpuStats.ResidentBytes = plan.bytes
	s.gpuStats.SourceTriangles = a.sourceTriangles * len(s.models)
	s.gpuStats.TotalPages = len(h.Groups)
	next := 0
	for instance, model := range s.models {
		base := uint32(start + instance*stride)
		f.jobs = append(f.jobs, base)
		w := f.words[base:]
		w[0], w[1], w[2], w[3], w[4] = uint32(len(h.Groups)), uint32(instance), a.hierarchy.offset, a.hierarchy.levels, uint32(stride)
		w[5], w[6], w[7] = 0, 0, 0
		w[18], w[19] = uint32(table), uint32(instances)
		clear(w[geometryStatsOffset:geometryHeaderWords])
		if history != nil {
			k := &history.key
			w[5], w[6] = uint32(k.width), uint32(k.height)
			for i, x := range matrix.Mat4Multiply(k.camera, k.projection) {
				w[60+i] = floatWord(x)
			}
		}
		if p.ortho {
			w[7] = 1
		}
		// Shadow jobs never read camera occlusion history. Reuse the first
		// row of its matrix for the parallel sides of the second strip.
		if p.twoStrips {
			w[7] = 2
			for i, offset := range p.otherSides {
				w[60+i] = floatWord(offset)
			}
		}
		writeVector(w[8:], p.eye)
		w[11] = floatWord(geometryScale(model))
		writeVector(w[12:], p.forward)
		w[15], w[16], w[17] = floatWord(max(1e-6, p.near)), floatWord(pixelError), floatWord(p.pixelScale)
		for i, x := range model {
			w[20+i] = floatWord(x)
		}
		for i, plane := range p.frustum.Planes {
			writeVector(w[36+i*4:], plane.Normal)
			w[39+i*4] = floatWord(plane.Dot)
		}
		if !c.verify {
			continue
		}
		for i, group := range h.Groups {
			page := &a.pages[i]
			at := table + i*geometryGroupWords
			if f.words[at] == absentGeometryGroup {
				continue
			}
			runs := uint32((geometryRecordCount(group) + 1) / 2)
			out := f.words[at+1] + uint32(instance)*f.words[at+2]
			for j := range runs {
				check := geometryCheck{at: out + j*5}
				if next < len(s.ranges) {
					r := s.ranges[next]
					if r.page == page && r.instance == uint32(instance) {
						check.command = [5]uint32{r.count, 1, r.first, 0, r.instance}
						next++
					}
				}
				if f.words[at+2] != 0 {
					f.expected = append(f.expected, check)
				} else if check.command[0] != 0 {
					check.at = out
					f.compactExpected = append(f.compactExpected, check)
				}
			}
		}
	}
	if c.verify && next != len(s.ranges) {
		panic("virtual geometry verification missed CPU ranges")
	}
	return true
}

func (c *geometryCompute) record(cmd vk.CommandBuffer, frame int) {
	f := &c.frames[frame]
	if len(f.jobs) == 0 {
		return
	}
	id := &c.shader.RenderId
	layout := vk.PipelineLayout(id.pipelineLayout.Handle)
	f.dispatchSet = vk.DescriptorSet(c.sets[frame].Handle)
	vk.CmdBindPipeline(cmd, vulkan_const.PipelineBindPointCompute, vk.Pipeline(id.computePipeline.Handle))
	vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointCompute, layout, 0, 1, &f.dispatchSet, 0, nil)
	f.jobOffset = uint32(len(f.words))
	f.words = append(f.words, f.jobs...)
	// Vulkan guarantees at least 65535 workgroups in X. Splitting here
	// keeps large arenas valid even on devices with the minimum limit.
	for left := len(f.jobs); left > 0; {
		n := min(left, 65535)
		vk.CmdPushConstants(cmd, layout, vk.ShaderStageFlags(vulkan_const.ShaderStageComputeBit), 0, 4, unsafe.Pointer(&f.jobOffset))
		vk.CmdDispatch(cmd, uint32(n), 1, 1)
		f.jobOffset += uint32(n)
		left -= n
	}
	f.jobs = f.jobs[:0]
	f.barrier = vk.MemoryBarrier{SType: vulkan_const.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vulkan_const.AccessShaderWriteBit), DstAccessMask: vk.AccessFlags(vulkan_const.AccessIndirectCommandReadBit | vulkan_const.AccessHostReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vulkan_const.PipelineStageComputeShaderBit), vk.PipelineStageFlags(vulkan_const.PipelineStageDrawIndirectBit|vulkan_const.PipelineStageHostBit), 0, 1, &f.barrier, 0, nil, 0, nil)
}
