//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/internal/texfilter"
)

// Upload and descriptor pages are recycled only after their fence retires.
// Bound state belongs to the active command list.
type graphicsCache struct {
	geometrySignature uintptr
	nextViewID        uint64
	indirect          indirectCache
	states            map[pipelineKey]pipeline
	*framePages
	globals, push, instance constantUpload
	bound                   drawBindings
	digests, lastDigests    map[shaderRef][32]byte
}
type framePages struct {
	uploads []uploadPage
	tables  []tablePage
}
type uploadPage struct {
	resource, address uintptr
	mapped            []byte
	used              int
}
type tablePage struct {
	views          []singleTextureView
	samplerKinds   []uint8 // samplerIndex + 1, zero for unknown slots
	samplers       [singleSamplerCount]uintptr
	heaps          [2]uintptr
	cpu, gpu, step [2]uintptr
	used           int
}

// Reserve immutable slots for six material and three depth samplers.
// Dynamic tables can fill the rest of the 2048-slot heap.
const singleSamplerCount = 9
const tableCapacity = 2048 - singleSamplerCount

func (g *graphicsCache) reset() {
	if g.framePages != nil {
		for i := range g.uploads {
			g.uploads[i].used = 0
		}
		for i := range g.tables {
			g.tables[i].used = 0
		}
	}
	g.globals.gpu, g.push.gpu, g.instance.gpu = 0, 0, 0
	g.unbind()
	g.digests, g.lastDigests = g.lastDigests, g.digests
	clear(g.digests)
}
func (g *graphicsCache) close() {
	release(g.geometrySignature)
	g.indirect.close()
	for _, p := range g.states {
		p.close()
	}
	*g = graphicsCache{}
}
func (g *framePages) close() {
	for _, p := range g.uploads {
		scalarCall(p.resource, 9, 0, 0)
		release(p.resource)
	}
	for _, p := range g.tables {
		release(p.heaps[0])
		release(p.heaps[1])
	}
	*g = framePages{}
}

func (d *Device) stage(src []byte) (uintptr, error) {
	page, offset, err := d.stageRange(src)
	if err != nil {
		return 0, err
	}
	return page.address + uintptr(offset), nil
}

func (d *Device) stageRange(src []byte) (*uploadPage, int, error) {
	return d.stageReserved(src, 0)
}

func (d *Device) stageReserved(src []byte, reserve int) (*uploadPage, int, error) {
	// 256-byte-aligned GPU addresses work for root CBVs, raw SRVs and vertices.
	size := (max(len(src), 1) + 255) &^ 255
	reserved := (max(size, reserve) + 255) &^ 255
	g := &d.graphics
	var p *uploadPage
	for i := range g.uploads {
		u := &g.uploads[i]
		if len(u.mapped)-u.used >= reserved {
			p = u
			break
		}
	}
	if p == nil {
		// Particle counts fluctuate from frame to frame. An exact-sized page
		// for each new peak would keep every prior committed resource alive.
		const quantum = 1 << 20
		n := quantum
		if reserved > n {
			n = (reserved + quantum - 1) &^ (quantum - 1)
		}
		resource, err := d.buffer(n, heapUpload, resourceGenericRead)
		if err != nil {
			return nil, 0, err
		}
		mapped, err := mapBuffer(resource, n, false)
		if err != nil {
			release(resource)
			return nil, 0, err
		}
		g.uploads = append(g.uploads, uploadPage{resource: resource, address: scalarCall(resource, 11), mapped: mapped})
		p = &g.uploads[len(g.uploads)-1]
	}
	offset := p.used
	copy(p.mapped[p.used:], src)
	clear(p.mapped[p.used+len(src) : p.used+size])
	p.used += reserved
	return p, offset, nil
}

func (d *Device) stageGlobals(src []byte) (uintptr, error) {
	return d.stageConstant(&d.graphics.globals, src)
}

// All transient table writers, including compute, overwrite the cached
// SRV and sampler identities in their range. The sampler tail remains read-only.
func (d *Device) tablesFor(count int) (*tablePage, error) {
	page, err := d.tableSpace(count)
	if err == nil && page.views != nil {
		clear(page.views[page.used : page.used+count])
		if page.samplerKinds != nil {
			clear(page.samplerKinds[page.used : page.used+count])
		}
	}
	return page, err
}

func (d *Device) tableSpace(count int) (*tablePage, error) {
	g := &d.graphics
	for i := range g.tables {
		if g.tables[i].used+count <= tableCapacity {
			return &g.tables[i], nil
		}
	}
	srv, err := d.descriptorHeap(0, tableCapacity, 1)
	if err != nil {
		return nil, err
	}
	sampler, err := d.descriptorHeap(1, tableCapacity+singleSamplerCount, 1)
	if err != nil {
		release(srv)
		return nil, err
	}
	page := tablePage{heaps: [2]uintptr{srv, sampler}}
	for i, heap := range page.heaps {
		page.cpu[i] = cpuStart(heap)
		page.gpu[i] = gpuStart(heap)
		page.step[i] = scalarCall(d.device, 15, uintptr(i))
	}
	g.tables = append(g.tables, page)
	return &g.tables[len(g.tables)-1], nil
}

type shaderView struct {
	format, dimension, mapping uint32
	_                          uint32
	data                       [6]uint32
}
type samplerDescription struct {
	filter, u, v, w     uint32
	bias                float32
	anisotropy, compare uint32
	border              [4]float32
	minLOD, maxLOD      float32
}

func (v descriptorView) srv(dimension uint32) shaderView {
	desc := shaderView{format: v.format, dimension: dimension, mapping: 5768, data: [6]uint32{v.firstMip, max(1, v.levels)}}
	if v.format == 0 {
		desc.format = formatRGBA8UNorm
	}
	if v.gray {
		desc.mapping = 4096 | (5 << 9)
	} // replicate R into RGB, force alpha to one
	if v.depth {
		desc.format = 41
	}
	return desc
}

func (v descriptorView) samplerWithLimit(limit uint32) samplerDescription {
	s := samplerDescription{u: 1, v: 1, w: 1, anisotropy: 1, compare: 8, maxLOD: math.MaxFloat32}
	if v.linear {
		s.filter = 0x15
		// Match Vulkan's anisotropic linear texture sampler. Blits expose
		// one level and use ordinary bilinear filtering.
		if v.levels > 1 {
			if v.depth || limit == 0 {
				limit = 16
			}
			if limit > 1 {
				s.filter, s.anisotropy = 0x55, limit
			}
		}
	}
	if v.depth {
		s.u, s.v, s.w = 3, 3, 3
	}
	return s
}

func (d *Device) bindSingleTexture(tex *Texture, profile int) error {
	g := &d.graphics
	bound := &g.bound
	snapshot := &bound.descriptors
	key := g.singleView(tex)
	if snapshot.valid && snapshot.single == key && snapshot.maxAnisotropy == profile {
		return nil
	}
	page, err := d.tableSpace(1)
	if err != nil {
		return err
	}
	i := page.used
	page.used++
	if page.views == nil {
		page.views = make([]singleTextureView, tableCapacity)
	}
	if page.views[i] != key {
		desc := key.view.srv(view2D)
		syscall.SyscallN(method(d.device, 18), d.device, key.view.image, uintptr(unsafe.Pointer(&desc)), page.cpu[0]+uintptr(i)*page.step[0])
		page.views[i] = key
	}
	limit := texfilter.Resolve(profile)
	kind := key.view.samplerIndex(limit)
	samplerGPU := page.samplers[kind]
	if samplerGPU == 0 {
		sampler := key.view.samplerWithLimit(limit)
		offset := uintptr(tableCapacity+kind) * page.step[1]
		syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sampler)), page.cpu[1]+offset)
		samplerGPU = page.gpu[1] + offset
		page.samplers[kind] = samplerGPU
	}
	if bound.heaps != page.heaps {
		syscall.SyscallN(method(d.list, 28), d.list, 2, uintptr(unsafe.Pointer(&page.heaps[0])))
		bound.heaps = page.heaps
		snapshot.valid = false
	}
	scalarCall(d.list, 32, 2, page.gpu[0]+uintptr(i)*page.step[0])
	if !snapshot.valid || snapshot.sampler != samplerGPU {
		scalarCall(d.list, 32, 3, samplerGPU)
	}
	snapshot.single, snapshot.sampler, snapshot.valid = key, samplerGPU, true
	snapshot.maxAnisotropy = profile
	return nil
}

func (d *Device) bindTables(layout []binding, b Bindings) error {
	if len(layout) == 0 {
		return nil
	}
	if len(layout) == 1 && layout[0].dimension == view2D && layout[0].count == 1 {
		return d.bindSingleTexture(b.Textures[layout[0].index][0], b.MaxAnisotropy)
	}
	bound := &d.graphics.bound
	snapshot := &bound.descriptors
	if snapshot.matches(layout, b) {
		return nil
	}
	*snapshot = descriptorSnapshot{views: snapshot.views[:0], sky: b.bufferView(8), post: b.bufferView(9),
		localLights: b.bufferView(localLightBinding), probes: b.bufferView(14), maxAnisotropy: b.MaxAnisotropy}
	reuse := true
	var srvs, samplers int
	for _, entry := range layout {
		srvs += int(entry.count)
		if entry.dimension != viewBuffer {
			samplers += int(entry.count)
		}
	}
	p, err := d.tableSpace(srvs)
	if err != nil {
		return err
	}
	srvStep, samplerStep := p.step[0], p.step[1]
	offset := uintptr(p.used)
	cpuSRV := p.cpu[0] + offset*srvStep
	cpuSampler := p.cpu[1] + offset*samplerStep
	if p.views == nil {
		p.views = make([]singleTextureView, tableCapacity)
	}
	if p.samplerKinds == nil {
		p.samplerKinds = make([]uint8, tableCapacity)
	}
	// Buffer views occupy only the SRV heap, so the two offsets can diverge.
	srvSlot, samplerSlot := p.used, p.used
	p.used += srvs
	limit := texfilter.Resolve(b.MaxAnisotropy)
	for _, entry := range layout {
		if entry.dimension == viewBuffer {
			// SPIRV-Cross ByteAddressBuffer views use raw R32_TYPELESS elements.
			src := b.Buffers[entry.index]
			var resource uintptr
			desc := shaderView{format: 39, dimension: viewBuffer, mapping: 5768}
			desc.data[2] = uint32(max(1, (len(src)+3)/4))
			desc.data[4] = 1
			if buf := b.bufferView(entry.index); buf.resource != 0 {
				resource = buf.resource
				desc.data[2] = buf.bytes / 4
			} else if len(src) > 0 {
				reuse = false
				page, offset, err := d.stageRange(src)
				if err != nil {
					return err
				}
				resource = page.resource
				desc.data[0] = uint32(offset / 4)
			}
			syscall.SyscallN(method(d.device, 18), d.device, resource, uintptr(unsafe.Pointer(&desc)), cpuSRV)
			p.views[srvSlot] = singleTextureView{}
			srvSlot++
			cpuSRV += srvStep
			continue
		}
		for j := range entry.count {
			var key singleTextureView
			if entry.dimension == view2D {
				key = d.graphics.singleView(b.Textures[entry.index][j])
				snapshot.views = append(snapshot.views, key.view)
			}
			// Only 2D views carry a resource generation. Always rewrite cube views.
			if key.id == 0 || p.views[srvSlot] != key {
				desc := key.view.srv(entry.dimension)
				syscall.SyscallN(method(d.device, 18), d.device, key.view.image, uintptr(unsafe.Pointer(&desc)), cpuSRV)
				p.views[srvSlot] = key
			}
			kind := uint8(key.view.samplerIndex(limit) + 1)
			if p.samplerKinds[samplerSlot] != kind {
				sampler := key.view.samplerWithLimit(limit)
				syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sampler)), cpuSampler)
				p.samplerKinds[samplerSlot] = kind
			}
			srvSlot++
			samplerSlot++
			cpuSRV += srvStep
			cpuSampler += samplerStep
		}
	}
	if bound.heaps != p.heaps {
		syscall.SyscallN(method(d.list, 28), d.list, 2, uintptr(unsafe.Pointer(&p.heaps[0])))
		bound.heaps = p.heaps
	}
	scalarCall(d.list, 32, 2, p.gpu[0]+offset*srvStep)
	if samplers != 0 {
		scalarCall(d.list, 32, 3, p.gpu[1]+offset*samplerStep)
	}
	snapshot.valid = reuse
	return nil
}

// DrawProgram uses packed captured instances directly, preserving their
// ordering and SV_InstanceID indexing for storage buffers and skinning.
func (d *Device) DrawProgram(p *Program, mesh *Mesh, instances []byte, stride uint32, b Bindings) error {
	return d.drawProgram(p, mesh, instances, stride, b, nil)
}

type indirectDraw struct {
	buffer                   uintptr
	command, instances, size uint32 // byte offsets and byte capacity
}

func (d *Device) drawProgram(p *Program, mesh *Mesh, instances []byte, stride uint32, b Bindings, indirect *indirectDraw) error {
	if !d.recording || mesh == nil || mesh.buffer == 0 || len(b.Globals) > 65536 {
		return errors.New("invalid D3D12 draw")
	}
	if b.InstanceCount != 0 {
		if indirect != nil || len(instances) != 0 || stride != 0 || p == nil {
			return errors.New("invalid D3D12 storage-only draw")
		}
		for _, input := range p.Inputs {
			if input.Slot != 0 {
				return errors.New("D3D12 storage-only draw requires mesh inputs only")
			}
		}
	} else if stride == 0 || stride > 2048 || (indirect == nil && len(instances) == 0) || len(instances)%int(stride) != 0 || len(instances) > math.MaxUint32 {
		return errors.New("invalid D3D12 draw or instance stream")
	}
	k, err := d.graphics.keyFor(p, b)
	if err != nil {
		return err
	}
	count := b.IndexCount
	if count == 0 {
		count = mesh.indexCount
	}
	if b.FirstIndex > mesh.indexCount || count > mesh.indexCount-b.FirstIndex {
		return errors.New("D3D12 draw range exceeds index buffer")
	}
	k.world = d.world.active != nil && !p.OIT && !p.DepthOnly && !p.Integer && !p.Selection && !p.Distortion && !p.Motion
	if d.scene != nil && d.scene.probe.active != nil {
		k.world = false
		k.probeCount = uint32(len(d.scene.probe.active.images))
	}
	state, err := d.graphicsPipeline(&k, p)
	if err != nil {
		return err
	}
	if p.OIT {
		if err := d.beginOIT(); err != nil {
			return err
		}
	} else if err := d.ResolveOIT(); err != nil {
		return err
	}
	if p.Distortion {
		if err := d.bindDistortion(); err != nil {
			return err
		}
		defer d.bindWorld()
	}
	var address uintptr
	size := uint32(len(instances))
	if indirect != nil {
		address = scalarCall(indirect.buffer, 11) + uintptr(indirect.instances)
		size = indirect.size
	} else if b.InstanceCount == 0 && b.InstanceCapacity == 0 && len(instances) <= 256 {
		// Many virtual-geometry ranges replay the same instance record.
		address, err = d.stageConstant(&d.graphics.instance, instances)
		if err != nil {
			return err
		}
	} else if b.InstanceCount == 0 {
		page, offset, err := d.stageReserved(instances, b.InstanceCapacity)
		if err != nil {
			return err
		}
		address = page.address + uintptr(offset)
	}
	globals, err := d.stageGlobals(b.Globals)
	if err != nil {
		return err
	}
	push, err := d.stageConstant(&d.graphics.push, b.Push)
	if err != nil {
		return err
	}
	bound := &d.graphics.bound
	if bound.state != state {
		bound.state = state
		scalarCall(d.list, 25, state.state)
		scalarCall(d.list, 30, state.signature)
		if p.Points {
			scalarCall(d.list, 20, 1)
		} else if p.Lines {
			scalarCall(d.list, 20, 2)
		} else {
			scalarCall(d.list, 20, 4)
		}
		// A root signature change invalidates all graphics root arguments.
		bound.globals, bound.push = 0, 0
		bound.descriptors.valid = false
	}
	if bound.globals != globals {
		scalarCall(d.list, 38, 0, globals)
		bound.globals = globals
	}
	if bound.push != push {
		scalarCall(d.list, 38, 1, push)
		bound.push = push
	}
	if err := d.bindTables(k.bindings[:k.bindingCount], b); err != nil {
		return err
	}
	if k.paged {
		if err := d.bindPlacements(k.bindings[:k.bindingCount], b); err != nil {
			return err
		}
	}
	instanceCount := uintptr(b.InstanceCount)
	if instanceCount == 0 {
		instanceCount = uintptr(len(instances) / int(stride))
	}
	if b.InstanceCount == 0 && (bound.instances != address || bound.stride != stride || bound.size != size) {
		vb := struct {
			address      uintptr
			size, stride uint32
		}{address, size, stride}
		syscall.SyscallN(method(d.list, 44), d.list, 1, 1, uintptr(unsafe.Pointer(&vb)))
		bound.instances, bound.stride, bound.size = address, stride, size
	}
	if b.geometry != nil {
		bound.meshBuffer = 0
		return d.executeGeometry(b.geometry)
	}
	if bound.meshBuffer != mesh.buffer {
		mesh.bind(d.list)
		bound.meshBuffer = mesh.buffer
	}
	if len(b.Textured) != 0 {
		return d.drawTexturedRanges(k.bindings[:k.bindingCount], b, count, instanceCount)
	}
	if mesh.indexCount != 0 {
		if indirect != nil {
			scalarCall(d.list, 59, d.graphics.indirect.draw, 1, indirect.buffer, uintptr(indirect.command), 0, 0)
			return nil
		}
		scalarCall(d.list, 13, uintptr(count), instanceCount, uintptr(b.FirstIndex), 0, 0)
	} else {
		scalarCall(d.list, 12, uintptr(mesh.vertexCount), instanceCount, 0, 0)
	}
	return nil
}
