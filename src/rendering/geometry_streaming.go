package rendering

import (
	"cmp"
	"log/slog"
	"slices"
	"sync"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/klib"
	"kaijuengine.com/rendering/gpu_types"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// In the editor the full CPU mesh supports exact picking and snapping.
// Packaged stages only load the metadata and roots before the first draw.
type virtualMesh struct {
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
	failed                    bool
	block                     *geometryBlock // nil for roots and nonresident pages
	offset, size, indexOffset int
	first                     uint32
	last                      uint64
	uploaded                  uint64
}

func prepareGeometryMesh(key string, vertices []Vertex, indices []uint32, h *vg.Hierarchy) *Mesh {
	m := NewMesh(key, vertices, indices)
	if h == nil || len(h.Groups) == 0 {
		return m
	}
	a := &virtualMesh{h: h, sourceTriangles: len(indices) / 3, vertices: vertices, indices: indices, pages: make([]geometryPage, len(h.Groups))}
	var roots geometryScratch
	for i := range h.Groups {
		if !h.Root(i) {
			continue
		}
		a.pages[i].first = uint32(len(roots.indices))
		start := len(roots.vertices)
		roots.appendGroup(a, i)
		a.pages[i].size = (len(roots.vertices)-start)*int(unsafe.Sizeof(Vertex{})) + (len(roots.indices)-int(a.pages[i].first))*4
	}
	m.pendingVerts = roots.vertices
	m.pendingIndexes = roots.indices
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
	for i := range h.Groups {
		if !h.Root(i) {
			continue
		}
		vertices, indices, err := data.ReadPage(i)
		if err != nil {
			return nil, err
		}
		a.pages[i].first = uint32(len(mesh.pendingIndexes))
		a.pages[i].size = len(vertices)*int(unsafe.Sizeof(Vertex{})) + len(indices)*4
		offset := uint32(len(mesh.pendingVerts))
		mesh.pendingVerts = append(mesh.pendingVerts, vertices...)
		for _, index := range indices {
			mesh.pendingIndexes = append(mesh.pendingIndexes, offset+index)
		}
	}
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
	local    map[uint32]uint32
}

func (s *geometryScratch) appendGroup(a *virtualMesh, i int) {
	if s.local == nil {
		s.local = make(map[uint32]uint32)
	}
	for _, c := range a.h.Groups[i].Clusters {
		for _, v := range a.h.Indices[c.First : c.First+c.Count] {
			local, ok := s.local[v]
			if !ok {
				local = uint32(len(s.vertices))
				s.vertices = append(s.vertices, a.vertices[v])
				s.local[v] = local
			}
			s.indices = append(s.indices, local)
		}
	}
}

// Blocks are persistently mapped. An allocation is only returned to the
// free list after the frame fence for its last use has passed.
type geometrySpan struct{ start, size int }
type geometryBlock struct {
	buffer gpu_types.Buffer
	memory gpu_types.DeviceMemory
	mapped []byte
	free   []geometrySpan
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
	b, mem, err := g.CreateBuffer(uintptr(size), usage, gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
	if err != nil {
		slog.Warn("Virtualized Geometry allocation failed", "error", err)
		return nil
	}
	block := &geometryBlock{buffer: b, memory: mem, free: []geometrySpan{{0, size}}}
	var ptr unsafe.Pointer
	if err = g.MapMemory(mem, 0, uintptr(size), 0, &ptr); err != nil {
		block.destroy(g)
		return nil
	}
	block.mapped = unsafe.Slice((*byte)(ptr), size)
	return block
}

func (b *geometryBlock) destroy(g *GPUDevice) {
	if b.mapped != nil {
		g.UnmapMemory(b.memory)
	}
	g.DestroyBuffer(b.buffer)
	g.LogicalDevice.dbg.remove(b.buffer.Handle)
	g.FreeMemory(b.memory)
	g.LogicalDevice.dbg.remove(b.memory.Handle)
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
	reads     map[*geometryPage]*geometryRead
	evictions uint64
	uploaded  int
	compute   geometryCompute
	frame     uint64
	settings  vg.Settings
	blocks    []*geometryBlock
	allocated int
	resident  map[*geometryPage]struct{}
	requested map[*geometryPage]int
	queue     []pageRequest
	scratch   geometryScratch
}

func (p *geometryPool) request(a *virtualMesh, i int, score float32) {
	page := &a.pages[i]
	if page.failed {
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
	for _, b := range p.blocks {
		b.destroy(g)
	}
	for page := range p.resident {
		*page = geometryPage{}
	}
	*p = geometryPool{}
}

func (p *geometryPool) allocate(g *GPUDevice, size int) (*geometryBlock, int) {
	for _, b := range p.blocks {
		if offset, ok := b.allocate(size); ok {
			return b, offset
		}
	}
	next := min(4<<20, (p.settings.MemoryBudgetMiB<<20)-p.allocated)
	if next >= size {
		b := newGeometryBlock(g, next, gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndexBufferBit)
		if b == nil {
			return nil, 0
		}
		p.blocks = append(p.blocks, b)
		p.allocated += next
		offset, _ := b.allocate(size)
		return b, offset
	}
	for {
		var oldest *geometryPage
		for page := range p.resident {
			if page.last+maxFramesInFlight <= p.frame && (oldest == nil || page.last < oldest.last) {
				oldest = page
			}
		}
		if oldest == nil {
			return nil, 0
		}
		b := oldest.block
		b.release(oldest.offset, oldest.size)
		delete(p.resident, oldest)
		p.evictions++
		*oldest = geometryPage{}
		if offset, ok := b.allocate(size); ok {
			return b, offset
		}
	}
}

// Called once after waiting for the current swapchain frame slot. Requests
// from all views in the previous frame compete for the same upload budget.
func (p *geometryPool) beginFrame(g *GPUDevice, settings vg.Settings) {
	if p.allocated > settings.MemoryBudgetMiB<<20 {
		g.LogicalDevice.WaitIdle()
		// Only the detail pool is budgeted. Keep the command buffers and
		// descriptors, which have independent lifetimes per swapchain slot.
		for _, b := range p.blocks {
			b.destroy(g)
		}
		for page := range p.resident {
			*page = geometryPage{}
		}
		p.blocks = nil
		clear(p.resident)
		p.allocated = 0
	}
	p.settings = settings
	p.compute.beginFrame(g.Painter.currentFrame)
	p.frame++
	p.uploaded = 0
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
	if len(p.queue) == 0 {
		return
	}
	if p.resident == nil {
		p.resident = make(map[*geometryPage]struct{})
	}
	slices.SortStableFunc(p.queue, func(a, b pageRequest) int { return cmp.Compare(b.score, a.score) })
	remaining := settings.UploadBudgetMiB << 20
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
			s := &p.scratch
			s.vertices = s.vertices[:0]
			s.indices = s.indices[:0]
			clear(s.local)
			s.appendGroup(r.asset, r.group)
			vertices, indices = s.vertices, s.indices
		}
		v, i := klib.StructSliceToByteArray(vertices), klib.StructSliceToByteArray(indices)
		size := (len(v) + len(i) + 15) &^ 15
		if size > remaining {
			break
		}
		block, offset := p.allocate(g, size)
		if block == nil {
			break
		}
		copy(block.mapped[offset:], v)
		copy(block.mapped[offset+len(v):], i)
		*page = geometryPage{block: block, offset: offset, size: size, indexOffset: offset + len(v), last: p.frame, uploaded: p.frame}
		p.uploaded += size
		p.resident[page] = struct{}{}
		delete(p.reads, page)
		remaining -= size
	}
	clear(p.requested)
	clear(p.queue)
	p.queue = p.queue[:0]
}
