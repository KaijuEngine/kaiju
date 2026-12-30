package rendering

import (
	"cmp"
	"log/slog"
	"slices"
	"sync"
	"unsafe"

	"kaijuengine.com/engine/geometry"

	"kaijuengine.com/rendering/gpu_types"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// In the editor the full CPU mesh supports exact picking and snapping.
// Packaged stages only load the metadata and roots before the first draw.
type virtualMesh struct {
	rootsOnly       bool
	shadowBounds    *virtualShadowBounds
	hierarchy       geometryHierarchyHandle
	commands        geometryCommandPlan
	h               *vg.Hierarchy
	sourceTriangles int
	archive         *vg.ArchiveMesh
	sourceOnce      sync.Once
	loadSource      func() ([]Vertex, []uint32, error)
	vertices        []Vertex
	indices         []uint32
	original        *Mesh
	pages           []geometryPage
}

type geometryPage struct {
	failed       bool
	group        uint32         // hierarchy index for changes reported after eviction
	block        *geometryBlock // nil for roots and nonresident pages
	offset, size int
	first        uint32
	last         uint64
	uploaded     uint64
}

func prepareGeometryMesh(key string, vertices []Vertex, indices []uint32, h *vg.Hierarchy) *Mesh {
	if h == nil || len(h.Groups) == 0 {
		return NewMesh(key, vertices, indices)
	}
	m := newMesh(key, vertices, indices)
	a := &virtualMesh{h: h, sourceTriangles: len(indices) / 3, vertices: vertices, indices: indices, pages: make([]geometryPage, len(h.Groups))}
	a.shadowBounds = buildVirtualShadowBounds(vertices, h)
	// Count root indices before gathering them. Growing vertex slices by
	// append repeatedly copies the whole mesh during a project open.
	count := 0
	for i := range h.Groups {
		if h.Root(i) {
			for _, c := range h.Groups[i].Clusters {
				count += int(c.Count)
			}
		}
	}
	roots := geometryScratch{
		vertices: make([]Vertex, 0, min(len(vertices), count)),
		indices:  make([]uint32, 0, count),
	}
	a.rootsOnly = true
	for i := range h.Groups {
		if !h.Root(i) {
			a.rootsOnly = false
			continue
		}
		a.pages[i].first = uint32(len(roots.indices))
		start := len(roots.vertices)
		roots.appendGroup(a, i)
		a.pages[i].size = (len(roots.vertices)-start)*int(unsafe.Sizeof(gpuVertex{})) + (len(roots.indices)-int(a.pages[i].first))*4
	}
	m.pendingVerts = roots.vertices
	m.pendingIndexes = roots.indices
	m.setVisibilityGeometry(roots.vertices, roots.indices)
	m.virtual = a
	return m
}

// ArchivedGeometry opens a cooked section if present. The caller retains
// the ordinary asset path for missing products and incompatible materials.
func (m *MeshCache) ArchivedGeometry(key string, source func() ([]Vertex, []uint32, error)) (*Mesh, error) {
	data, err := vg.OpenArchiveMesh(m.assetDatabase, key)
	if err != nil || data == nil {
		return nil, err
	}
	h := data.Hierarchy
	a := &virtualMesh{h: h, sourceTriangles: data.SourceTriangles, archive: data, loadSource: source, pages: make([]geometryPage, len(h.Groups))}
	mesh := &Mesh{key: key, bounds: geometry.AABBFromMinMax(data.Min, data.Max), virtual: a}
	a.rootsOnly = true
	for i := range h.Groups {
		if !h.Root(i) {
			a.rootsOnly = false
			continue
		}
		vertices, indices, err := data.ReadPage(i)
		if err != nil {
			return nil, err
		}
		a.pages[i].first = uint32(len(mesh.pendingIndexes))
		a.pages[i].size = len(vertices)*int(unsafe.Sizeof(gpuVertex{})) + len(indices)*4
		offset := uint32(len(mesh.pendingVerts))
		mesh.pendingVerts = append(mesh.pendingVerts, vertices...)
		for _, index := range indices {
			mesh.pendingIndexes = append(mesh.pendingIndexes, offset+index)
		}
	}
	mesh.setVisibilityGeometry(mesh.pendingVerts, mesh.pendingIndexes)
	return m.AddMesh(mesh), nil
}

func (a *virtualMesh) ensureSource() bool {
	a.sourceOnce.Do(func() {
		if a.loadSource == nil {
			return
		}
		var err error
		a.vertices, a.indices, err = a.loadSource()
		a.loadSource = nil
		if err != nil {
			slog.Warn("Could not read original geometry", "error", err)
			a.vertices, a.indices = nil, nil
		}
	})
	return len(a.vertices) > 0
}

type geometryScratch struct {
	vertices []Vertex
	indices  []uint32
	local    []uint32 // one-based root index for each source vertex
}

func (s *geometryScratch) appendGroup(a *virtualMesh, i int) {
	if s.local == nil {
		s.local = make([]uint32, len(a.vertices))
	}
	for _, c := range a.h.Groups[i].Clusters {
		for _, v := range a.h.Indices[c.First : c.First+c.Count] {
			local := s.local[v]
			if local == 0 {
				s.vertices = append(s.vertices, a.vertices[v])
				local = uint32(len(s.vertices))
				s.local[v] = local
			}
			s.indices = append(s.indices, local-1)
		}
	}
}

// Root groups share one vertex remap. Each streamed page is
// independent and can reference at most one vertex per validated index.
// A small reusable table avoids allocating or hashing through a Go map for
// every index on the render thread. Zero is empty, local indices are 1-based.
const (
	maxGeometryPageIndices = vg.ClustersPerGroup * vg.MaxClusterTriangles * 3
	geometrySlotBits       = 13 // 8192 slots for at most 6144 distinct indices
)

type geometryPageScratch struct {
	vertices [maxGeometryPageIndices]Vertex
	indices  [maxGeometryPageIndices]uint32
	slots    [1 << geometrySlotBits]uint16
	source   [maxGeometryPageIndices]uint32
}

func (s *geometryPageScratch) gather(a *virtualMesh, i int) ([]Vertex, []uint32) {
	clear(s.slots[:])
	vertices, indices := s.vertices[:0], s.indices[:0]
	for _, c := range a.h.Groups[i].Clusters {
		for _, v := range a.h.Indices[c.First : c.First+c.Count] {
			slot := (v * 2654435761) >> (32 - geometrySlotBits)
			local := s.slots[slot]
			for local != 0 && s.source[local-1] != v {
				slot = (slot + 1) & (uint32(len(s.slots)) - 1)
				local = s.slots[slot]
			}
			if local == 0 {
				s.source[len(vertices)] = v
				vertices = append(vertices, a.vertices[v])
				local = uint16(len(vertices))
				s.slots[slot] = local
			}
			indices = append(indices, uint32(local-1))
		}
	}
	return vertices, indices
}

// Detail blocks prefer device-local memory. Only staging, command data and
// fallback blocks are mapped. Never reuse a range still referenced by a frame.
type geometrySpan struct{ start, size int }

// Queue-backed buffers share page layout and residency with the CPU selector.
// Their writes are ordered after earlier submissions by the backend.
type geometryPageBuffer interface {
	backendResource
	upload(offset, size int, vertices []Vertex, indices []uint32) uint32
}

type geometryPageBackend interface {
	newGeometryBuffer(size int) geometryPageBuffer
}

type geometryBlock struct {
	native   geometryPageBuffer
	capacity int
	slot     int // index in the detail pool, stable for the lifetime of the block
	buffer   gpu_types.Buffer
	memory   gpu_types.DeviceMemory
	mapped   []byte
	free     []geometrySpan
}

// Both bindings start at the beginning of the block. Place every page on
// a vertex boundary and rebase indices once on upload, so adjacent pages
// can be submitted in one multi-draw without rebinding either buffer.
const geometryStride = int(unsafe.Sizeof(gpuVertex{}))

func geometryPageSize(vertices, indices int) int {
	return (vertices + (4*indices+geometryStride-1)/geometryStride) * geometryStride
}

func (b *geometryBlock) upload(offset int, vertices []Vertex, indices []uint32) uint32 {
	return writeGeometryPage(b.mapped[offset:], offset, vertices, indices)
}

// Address indices relative to the final block, even when writing to staging.
func writeGeometryPage(dst []byte, offset int, vertices []Vertex, indices []uint32) uint32 {
	copyGPUVertices(unsafe.Slice((*gpuVertex)(unsafe.Pointer(unsafe.SliceData(dst))), len(vertices)), vertices)
	vertexBytes := len(vertices) * geometryStride
	out := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[vertexBytes])), len(indices))
	base := uint32(offset / geometryStride)
	for i, idx := range indices {
		out[i] = base + idx
	}
	return uint32((offset + vertexBytes) / 4)
}

func (b *geometryBlock) allocate(size int) (int, bool) {
	for i, f := range b.free {
		if f.size < size {
			continue
		}
		if f.size == size {
			b.free = slices.Delete(b.free, i, i+1)
		} else {
			b.free[i] = geometrySpan{f.start + size, f.size - size}
		}
		return f.start, true
	}
	return 0, false
}

func (b *geometryBlock) release(start, size int) {
	i, _ := slices.BinarySearchFunc(b.free, start, func(s geometrySpan, k int) int { return cmp.Compare(s.start, k) })
	if i < len(b.free) && start+size == b.free[i].start {
		size += b.free[i].size
		b.free = slices.Delete(b.free, i, i+1)
	}
	if i > 0 && b.free[i-1].start+b.free[i-1].size == start {
		b.free[i-1].size += size
	} else {
		b.free = slices.Insert(b.free, i, geometrySpan{start, size})
	}
}

func newGeometryBlock(g *GPUDevice, size int, usage gpu_types.BufferUsageFlags) *geometryBlock {
	return allocateGeometryBlock(g, size, usage, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
}

func allocateGeometryBlock(g *GPUDevice, size int, usage gpu_types.BufferUsageFlags, flags gpu_types.MemoryPropertyFlags) *geometryBlock {
	b, mem, err := g.CreateBuffer(uintptr(size), usage, flags)
	if err != nil {
		if b.IsValid() {
			g.DestroyBuffer(b)
		}
		if mem.IsValid() {
			g.FreeMemory(mem)
		}
		slog.Warn("Virtualized Geometry allocation failed", "error", err)
		return nil
	}
	block := &geometryBlock{buffer: b, memory: mem, capacity: size, free: []geometrySpan{{0, size}}}
	if flags&gpu_types.MemoryPropertyHostVisibleBit == 0 {
		return block
	}
	var ptr unsafe.Pointer
	if err = g.MapMemory(mem, 0, uintptr(size), 0, &ptr); err != nil {
		block.destroy(g)
		return nil
	}
	block.mapped = unsafe.Slice((*byte)(ptr), size)
	return block
}

func (b *geometryBlock) destroy(g *GPUDevice) {
	if b.native != nil {
		b.native.Close()
		return
	}
	if b.mapped != nil {
		g.UnmapMemory(b.memory)
	}
	g.DestroyBuffer(b.buffer)
	g.FreeMemory(b.memory)
}

type pageRequest struct {
	asset *virtualMesh
	group int
	score float32
}

type geometryRead struct {
	done     chan struct{}
	vertices []Vertex
	indices  []uint32
	err      error
}

type geometryPool struct {
	shadowPages      shadowPageChanges
	flushRequested   bool
	flushPending     uint32 // submitted slots with stale feedback
	detailReaders    uint32 // subset that may still read pre-flush blocks
	retiring         []*geometryBlock
	retiringBytes    int
	streaming        GeometryStreamingStats
	depthPyramid     gpuDepthPyramid
	transfers        [maxFramesInFlight]geometryTransfer
	deviceLocalBytes int
	stagedBytes      int
	reads            map[*geometryPage]*geometryRead
	evictions        uint64
	uploaded         int
	compute          geometryCompute
	frame            uint64
	settings         vg.Settings
	blocks           []*geometryBlock
	allocated        int
	resident         map[*geometryPage]struct{}
	requested        map[*geometryPage]int
	queue            []pageRequest
	scratch          *geometryPageScratch
}

// GeometryStreamingStats describes one frame of the shared detail pool.
// It excludes pinned roots, hierarchy tables and transfer arenas. EvictedPages
// counts pressure replacements separately from explicit or budget resets.
// RetiringBytes is detached storage awaiting fences or driver release. Add it to
// PoolBytes to get the total physical detail storage during a budget shrink.
type GeometryStreamingStats struct {
	Frame                        uint64
	UploadedBytes, UploadedPages int
	EvictedPages, FlushedPages   int
	ResidentPages, PoolBytes     int
	RetiringBytes                int
	Flushed                      bool
}

// GeometryStreamingStats returns the latest pool counters. Read on the render
// thread or after draining it and before submitting another frame.
// Unlike per-view geometry counts, these include uploads for offscreen casters
// and are available even when the camera sees no virtual meshes.
func (g *GPUDevice) GeometryStreamingStats() GeometryStreamingStats {
	return g.geometry.streaming
}

// RequestGeometryFlush schedules a cold detail cache at the next frame
// boundary. Call on the render thread. Discard all detail and requests,
// retaining the pool's storage until its readers finish. Roots stay drawable.
func (g *GPUDevice) RequestGeometryFlush() {
	g.geometry.flushRequested = true
}

func (p *geometryPool) request(a *virtualMesh, i int, score float32) {
	page := &a.pages[i]
	if page.failed || page.block != nil {
		return
	}
	if p.requested == nil {
		p.requested = make(map[*geometryPage]int)
	}
	if n, ok := p.requested[page]; ok {
		p.queue[n].score = max(p.queue[n].score, score)
		return
	}
	p.requested[page] = len(p.queue)
	p.queue = append(p.queue, pageRequest{a, i, score})
}

// Read independently checksummed pages off the render thread. A completed
// read remains queued until it fits the upload budget or is no longer wanted.
// No worker touches GPU state or waits on a consumer during shutdown.
func (p *geometryPool) archivePage(r pageRequest) *geometryRead {
	page := &r.asset.pages[r.group]
	if read := p.reads[page]; read != nil {
		select {
		case <-read.done:
			if read.err != nil {
				slog.Warn("Virtualized Geometry page unavailable, keeping coarse geometry", "group", r.group, "error", read.err)
				page.failed = true
				delete(p.reads, page)
				return nil
			}
			return read
		default:
			return nil
		}
	}
	if len(p.reads) >= 16 {
		return nil
	}
	if p.reads == nil {
		p.reads = make(map[*geometryPage]*geometryRead)
	}
	read := &geometryRead{done: make(chan struct{})}
	p.reads[page] = read
	go func() {
		defer close(read.done)
		read.vertices, read.indices, read.err = r.asset.archive.ReadPage(r.group)
	}()
	return nil
}

func (p *geometryPool) destroy(g *GPUDevice) {
	p.compute.destroy(g)
	p.depthPyramid.destroy(g)
	for i := range p.transfers {
		p.transfers[i].destroy(g)
	}
	p.releaseRetiring(g, len(p.retiring))
	for _, b := range p.blocks {
		b.destroy(g)
	}
	for page := range p.resident {
		*page = geometryPage{}
	}
	*p = geometryPool{}
}

func (p *geometryPool) allocate(g *GPUDevice, size int) (*geometryBlock, int) {
	if p.detailReaders != 0 {
		return nil, 0
	}
	for _, b := range p.blocks {
		if offset, ok := b.allocate(size); ok {
			return b, offset
		}
	}
	next := min(4<<20, (p.settings.MemoryBudgetMiB<<20)-p.allocated)
	if next >= size {
		// The retired tail still owns the unused slots in p.blocks.
		if len(p.retiring) != 0 {
			return nil, 0
		}
		var b *geometryBlock
		if backend, ok := g.LogicalDevice.backend.(geometryPageBackend); ok {
			b = &geometryBlock{native: backend.newGeometryBuffer(next), capacity: next, free: []geometrySpan{{0, next}}}
		} else {
			const usage = gpu_types.BufferUsageVertexBufferBit | gpu_types.BufferUsageIndexBufferBit
			b = allocateGeometryBlock(g, next, usage|gpu_types.BufferUsageTransferDstBit, gpu_types.MemoryPropertyDeviceLocalBit)
			if b != nil {
				p.deviceLocalBytes += next
			} else {
				b = newGeometryBlock(g, next, usage)
			}
		}
		if b == nil {
			return nil, 0
		}
		b.slot = len(p.blocks)
		p.blocks = append(p.blocks, b)
		p.allocated += next
		offset, _ := b.allocate(size)
		return b, offset
	}
	for {
		var oldest *geometryPage
		for page := range p.resident {
			if page.last+maxFramesInFlight > p.frame {
				continue
			}
			// Equal ages are common after a camera cut. Break ties by
			// address to avoid scattering holes in a random map order.
			if oldest == nil || page.last < oldest.last ||
				(page.last == oldest.last && (page.block.slot < oldest.block.slot ||
					(page.block == oldest.block && page.offset < oldest.offset))) {
				oldest = page
			}
		}
		if oldest == nil {
			return nil, 0
		}
		b := oldest.block
		b.release(oldest.offset, oldest.size)
		delete(p.resident, oldest)
		p.shadowPages.record(oldest, false)
		p.evictions++
		*oldest = geometryPage{}
		if offset, ok := b.allocate(size); ok {
			return b, offset
		}
	}
}

func (p *geometryPool) discardDetail(g *GPUDevice) {
	p.compute.pageRevision++
	p.flushRequested = false
	clear(p.requested)
	clear(p.queue)
	p.queue = p.queue[:0]
	// The normal read sweep below retires completed reads. Keep active
	// archive workers inside the concurrency limit across repeated flushes.
	p.streaming.Flushed = true
	p.streaming.FlushedPages = len(p.resident)
	clear(g.passes.shadowCache[:])
	for page := range p.resident {
		*page = geometryPage{}
	}
	clear(p.resident)
}

// The verification path drains the device to check every outstanding result.
func (p *geometryPool) resetDetail(g *GPUDevice) {
	p.flushPending = 0
	p.detailReaders = 0
	for i := range p.compute.frames {
		p.compute.feedback(p, i)
	}
	p.discardDetail(g)
	p.releaseRetiring(g, len(p.retiring))
	for _, b := range p.blocks {
		b.destroy(g)
	}
	p.blocks = nil
	p.allocated = 0
	p.deviceLocalBytes = 0
}

// Invalidate residency immediately. Even slots without compute feedback can
// reference detail via CPU draws. Until their fences signal, neither mapped
// writes nor transfers are safe. Repeated flushes discard newer feedback but
// root-only draws cannot extend the lifetime of the old detail blocks.
func (p *geometryPool) flushDetail(g *GPUDevice, budget int) {
	p.discardDetail(g)
	for i := range p.compute.frames {
		if p.compute.frames[i].submitted {
			p.flushPending |= 1 << i
		}
	}
	if p.detailReaders == 0 {
		p.detailReaders = p.flushPending
	}
	// Keep the largest prefix that fits, preserving block slots. The detached
	// tail shares the original slice until retirement completes. No new
	// blocks can be appended while these slots are still occupied.
	end := len(p.blocks) + len(p.retiring)
	for len(p.blocks) > 0 && p.allocated > budget {
		i := len(p.blocks) - 1
		b := p.blocks[i]
		p.allocated -= b.capacity
		p.retiringBytes += b.capacity
		if b.mapped == nil {
			p.deviceLocalBytes -= b.capacity
		}
		p.blocks = p.blocks[:i]
	}
	p.retiring = p.blocks[len(p.blocks):end]
	for _, b := range p.blocks {
		b.free = append(b.free[:0], geometrySpan{0, b.capacity})
	}
}

// The owning fences have signaled. Free from the end so the remaining
// tail stays adjacent to the active blocks even across another reduction.
func (p *geometryPool) releaseRetiring(g *GPUDevice, limit int) {
	if len(p.retiring) == 0 {
		return
	}
	r := g.LogicalDevice.bufferTrash.activeReleaser()
	keep := max(0, len(p.retiring)-limit)
	for _, b := range p.retiring[keep:] {
		if b.mapped != nil {
			r.UnmapMemory(b.memory)
		}
		r.DestroyBuffer(b.buffer)
		r.FreeMemory(b.memory)
		p.retiringBytes -= b.capacity
	}
	clear(p.retiring[keep:])
	p.retiring = p.retiring[:keep]
	if keep == 0 {
		p.retiring = nil
	}
}

// A feedback entry pins its hierarchy span until the slot fence. Drop stale
// requests without reading GPU memory and preserve submission accounting.
// Swapchain recreation drains the device, including any removed slots.
func (p *geometryPool) retireFlush(slot, slots int) {
	for i := range p.compute.frames {
		removed := slots > 0 && i >= slots
		if (i != slot && !removed) || p.flushPending&(1<<i) == 0 {
			continue
		}
		f := &p.compute.frames[i]
		clear(f.feedback)
		f.feedback = f.feedback[:0]
		p.flushPending &^= 1 << i
	}
	p.detailReaders &= p.flushPending
}

// Called once after waiting for the current swapchain frame slot. Requests
// from all views in the previous frame compete for the same upload budget.
func (p *geometryPool) beginFrame(g *GPUDevice, settings vg.Settings) {
	p.shadowPages.reset()
	g.static.casters.used = false
	pages := &g.static.pages
	pages.arena.advance(g)
	pages.stats = StaticPageStats{ResidentBytes: pages.stats.ResidentBytes, ArenaBytes: pages.stats.ArenaBytes, ShadowVertexBytes: pages.stats.ShadowVertexBytes}
	p.streaming = GeometryStreamingStats{Frame: p.frame + 1}
	budget := settings.MemoryBudgetMiB << 20
	flush := p.flushRequested || p.allocated > budget
	if p.settings.PixelError != settings.PixelError || flush {
		p.depthPyramid.invalidate()
	}
	if flush && p.compute.verify {
		g.LogicalDevice.WaitIdle()
		p.resetDetail(g)
	} else if flush {
		p.flushDetail(g, budget)
	}
	p.settings = settings
	slot := g.Painter.currentFrame
	if p.flushPending != 0 {
		p.retireFlush(slot, len(g.LogicalDevice.SwapChain.Images))
	}
	if p.detailReaders == 0 {
		// Bound driver deallocation work on a large budget reduction.
		// Existing blocks can still take fresh uploads after the fence.
		p.releaseRetiring(g, 4)
	}
	g.static.feedbackFrame = g.static.shadows[slot].begin(p.frame+1, p.compute.frames[slot].submitted)
	p.compute.feedback(p, slot)
	p.depthPyramid.beginFrame(g)
	p.compute.beginFrame(g.Painter.currentFrame, g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	p.frame++
	p.uploaded = 0
	p.stagedBytes = 0
	transfer := &p.transfers[g.Painter.currentFrame]
	transfer.recycle(g, settings.UploadBudgetMiB<<20)
	if p.deviceLocalBytes > 0 && settings.UploadBudgetMiB > 0 {
		transfer.warm(g, settings.UploadBudgetMiB<<20)
	}
	p.streamPages(g, transfer)
}

// Service the preceding frame's requests once, before any view records draws.
// Only device-local Vulkan blocks need an explicit transfer command buffer.
func (p *geometryPool) streamPages(g *GPUDevice, transfer *geometryTransfer) {
	for page, read := range p.reads {
		if _, wanted := p.requested[page]; wanted {
			continue
		}
		select {
		case <-read.done:
			delete(p.reads, page)
		default:
		}
	}
	p.streaming.ResidentPages = len(p.resident)
	p.streaming.PoolBytes = p.allocated
	p.streaming.RetiringBytes = p.retiringBytes
	if len(p.queue) == 0 || p.detailReaders != 0 {
		return
	}
	if p.resident == nil {
		p.resident = make(map[*geometryPage]struct{})
	}
	slices.SortStableFunc(p.queue, func(a, b pageRequest) int { return cmp.Compare(b.score, a.score) })
	remaining := p.settings.UploadBudgetMiB << 20
	evictions := p.evictions
	for _, r := range p.queue {
		page := &r.asset.pages[r.group]
		var vertices []Vertex
		var indices []uint32
		if r.asset.archive != nil {
			read := p.archivePage(r)
			if read == nil {
				continue
			}
			vertices, indices = read.vertices, read.indices
		} else {
			if p.scratch == nil {
				p.scratch = new(geometryPageScratch)
			}
			vertices, indices = p.scratch.gather(r.asset, r.group)
		}
		size := geometryPageSize(len(vertices), len(indices))
		if size > remaining {
			break
		}
		block, offset := p.allocate(g, size)
		if block == nil {
			break
		}
		var first uint32
		if block.native != nil {
			first = block.native.upload(offset, size, vertices, indices)
		} else if block.mapped != nil {
			first = block.upload(offset, vertices, indices)
		} else {
			if p.stagedBytes == 0 && !transfer.begin(g, remaining, len(p.queue)) {
				// No data was made resident. The parent cut stays drawable.
				block.release(offset, size)
				break
			}
			first = transfer.stage(block, p.stagedBytes, offset, size, vertices, indices)
			p.stagedBytes += size
		}
		*page = geometryPage{group: uint32(r.group), block: block, offset: offset, size: size, first: first, last: p.frame, uploaded: p.frame}
		p.shadowPages.record(page, true)
		p.uploaded += size
		p.resident[page] = struct{}{}
		delete(p.reads, page)
		remaining -= size
	}
	if p.stagedBytes != 0 && !transfer.enqueue(g) {
		p.discardStagedPages()
	}
	p.streaming.UploadedBytes = p.uploaded
	p.streaming.EvictedPages = int(p.evictions - evictions)
	p.streaming.UploadedPages = len(p.resident) - p.streaming.ResidentPages + p.streaming.EvictedPages
	p.streaming.ResidentPages = len(p.resident)
	p.streaming.PoolBytes = p.allocated
	if p.uploaded != 0 || p.evictions != evictions {
		p.compute.pageRevision++
		p.depthPyramid.invalidate()
	}
	clear(p.requested)
	clear(p.queue)
	p.queue = p.queue[:0]
}
