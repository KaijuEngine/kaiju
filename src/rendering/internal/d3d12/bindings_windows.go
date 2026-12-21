//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"bytes"
	"errors"
	"math"
	"syscall"
	"unsafe"
)

// The queue fence in End permits recycling all pages together at the next
// Begin. Grow by pages rather than invalidating in-flight GPU addresses.
type graphicsCache struct {
	indirect   indirectCache
	states     map[pipelineKey]pipeline
	uploads    []uploadPage
	tables     []tablePage
	globalData []byte
	globalGPU  uintptr
}
type uploadPage struct {
	resource, address uintptr
	mapped            []byte
	used              int
}
type tablePage struct {
	heaps [2]uintptr
	used  int
}

const tableCapacity = 2048 // D3D12 maximum shader-visible sampler heap size.

func (g *graphicsCache) reset() {
	for i := range g.uploads {
		g.uploads[i].used = 0
	}
	for i := range g.tables {
		g.tables[i].used = 0
	}
	g.globalGPU = 0
}
func (g *graphicsCache) close() {
	g.indirect.close()
	for _, p := range g.states {
		p.close()
	}
	for _, p := range g.uploads {
		scalarCall(p.resource, 9, 0, 0)
		release(p.resource)
	}
	for _, p := range g.tables {
		release(p.heaps[0])
		release(p.heaps[1])
	}
	*g = graphicsCache{}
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
	g := &d.graphics
	if g.globalGPU != 0 && bytes.Equal(g.globalData, src) {
		return g.globalGPU, nil
	}
	addr, err := d.stage(src)
	if err != nil {
		return 0, err
	}
	g.globalData = append(g.globalData[:0], src...)
	g.globalGPU = addr
	return addr, nil
}

func (d *Device) tablesFor(count int) (*tablePage, error) {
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
	sampler, err := d.descriptorHeap(1, tableCapacity, 1)
	if err != nil {
		release(srv)
		return nil, err
	}
	g.tables = append(g.tables, tablePage{heaps: [2]uintptr{srv, sampler}})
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

func (d *Device) bindTables(layout []binding, b Bindings) error {
	if len(layout) == 0 {
		return nil
	}
	var srvs, samplers int
	for _, entry := range layout {
		srvs += int(entry.count)
		if entry.dimension != viewBuffer {
			samplers += int(entry.count)
		}
	}
	p, err := d.tablesFor(srvs)
	if err != nil {
		return err
	}
	srvStep, samplerStep := scalarCall(d.device, 15, 0), scalarCall(d.device, 15, 1)
	offset := uintptr(p.used)
	cpuSRV := cpuStart(p.heaps[0]) + offset*srvStep
	cpuSampler := cpuStart(p.heaps[1]) + offset*samplerStep
	p.used += srvs
	for _, entry := range layout {
		if entry.dimension == viewBuffer {
			// SPIRV-Cross ByteAddressBuffer views use raw R32_TYPELESS elements.
			src := b.Buffers[entry.index]
			var resource uintptr
			desc := shaderView{format: 39, dimension: viewBuffer, mapping: 5768}
			desc.data[2] = uint32(max(1, (len(src)+3)/4))
			desc.data[4] = 1
			if b.Sky != nil && entry.index == 8 {
				resource = b.Sky.data.resource
				desc.data[2] = b.Sky.data.bytes / 4
			} else if b.post != nil && entry.index == 9 {
				resource = b.post.resource
				desc.data[2] = b.post.bytes / 4
			} else if len(src) > 0 {
				page, offset, err := d.stageRange(src)
				if err != nil {
					return err
				}
				resource = page.resource
				desc.data[0] = uint32(offset / 4)
			}
			syscall.SyscallN(method(d.device, 18), d.device, resource, uintptr(unsafe.Pointer(&desc)), cpuSRV)
			cpuSRV += srvStep
			continue
		}
		for j := range entry.count {
			var resource uintptr
			desc := shaderView{format: formatRGBA8UNorm, dimension: entry.dimension, mapping: 5768, data: [6]uint32{0, 1}}
			sampler := samplerDescription{u: 1, v: 1, w: 1, anisotropy: 1, compare: 8, maxLOD: math.MaxFloat32}
			if entry.dimension == view2D {
				if tex := b.Textures[entry.index][j]; tex != nil {
					resource = tex.image
					desc.data[0], desc.data[1] = tex.firstMip, max(1, tex.levels)
					if tex.linear {
						sampler.filter = 0x15
						// Match Vulkan's anisotropic linear texture sampler.
						// Blits expose one level and use ordinary bilinear filtering.
						if tex.levels > 1 {
							sampler.filter, sampler.anisotropy = 0x55, 16
						}
					}
					if tex.format != 0 {
						desc.format = tex.format
					}
					if tex.grayView {
						desc.mapping = 4096 | (5 << 9) // replicate R into RGB, force alpha to one
					}
					if tex.depthSRV {
						desc.format = 41
						sampler.u, sampler.v, sampler.w = 3, 3, 3
					}
				}
			}
			syscall.SyscallN(method(d.device, 18), d.device, resource, uintptr(unsafe.Pointer(&desc)), cpuSRV)
			syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sampler)), cpuSampler)
			cpuSRV += srvStep
			cpuSampler += samplerStep
		}
	}
	heapCount := uintptr(1)
	if samplers != 0 {
		heapCount++
	}
	syscall.SyscallN(method(d.list, 28), d.list, heapCount, uintptr(unsafe.Pointer(&p.heaps[0])))
	scalarCall(d.list, 32, 2, gpuStart(p.heaps[0])+offset*srvStep)
	if samplers != 0 {
		scalarCall(d.list, 32, 3, gpuStart(p.heaps[1])+offset*samplerStep)
	}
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
	k, err := keyFor(p, b)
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
	push, err := d.stage(b.Push)
	if err != nil {
		return err
	}
	scalarCall(d.list, 25, state.state)
	scalarCall(d.list, 30, state.signature)
	scalarCall(d.list, 38, 0, globals)
	scalarCall(d.list, 38, 1, push)
	if err := d.bindTables(k.bindings[:k.bindingCount], b); err != nil {
		return err
	}
	if p.Lines {
		scalarCall(d.list, 20, 2)
	} else {
		scalarCall(d.list, 20, 4)
	}
	instanceCount := uintptr(b.InstanceCount)
	if instanceCount == 0 {
		vb := struct {
			address      uintptr
			size, stride uint32
		}{address, size, stride}
		syscall.SyscallN(method(d.list, 44), d.list, 1, 1, uintptr(unsafe.Pointer(&vb)))
		instanceCount = uintptr(len(instances) / int(stride))
	}
	if mesh.bind(d.list) != 0 {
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
