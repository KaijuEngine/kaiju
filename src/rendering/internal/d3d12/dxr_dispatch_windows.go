//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"log/slog"
	"syscall"
	"unsafe"
)

// RayScene addresses are valid through submission of the current frame.
// The hit shaders use word offsets into MeshWords in place of Vulkan buffer
// references. An absent material or mask table has a zero address.
type RayScene struct {
	TLAS                                 *Acceleration
	Masks, HitData, HitTexels, MeshWords uintptr
}

// Each effect has its own RayPass. Both the inline and dedicated pipelines
// share a root signature, so either can feed the same compute denoiser.
type RayPass struct {
	owner     *Device
	query     pipeline
	resolve   pipeline
	trace     rayState
	failure   string
	dedicated bool
	output    Texture
	signal    cameraBuffer
	history   [2]cameraBuffer
}

// Slot follows the view's history, independently of the in-flight frame.
// FilterPush selects a compute resolve. GridPush optionally filters the
// display grid first. Omit Library for inline queries in the trace dispatch.
type RayFrame struct {
	Scene                      RayScene
	Textures                   [4]*Texture // HDR, position, normal, motion (or position again)
	Width, Height, Slot        int
	TraceWidth, TraceHeight    int
	GridPush                   []byte
	Lighting, Push, FilterPush []byte
	Compute, Library, Resolve  []byte
}

func (p *RayPass) Dedicated() bool         { return p.dedicated }
func (p *RayPass) PipelineFailure() string { return p.failure }
func (p *RayPass) OutputBytes() uint64     { return uint64(p.output.width*p.output.height) * 8 }
func (p *RayPass) HistoryBytes() uint64 {
	if p.history[0].resource == 0 {
		return 0
	}
	return uint64(p.signal.bytes) + uint64(p.history[0].bytes) + uint64(p.history[1].bytes)
}

func (p *RayPass) releaseTargets() {
	p.output.Close()
	p.owner.retire(p.signal.resource)
	p.signal = cameraBuffer{}
	for i := range p.history {
		p.owner.retire(p.history[i].resource)
		p.history[i] = cameraBuffer{}
	}
}

func (p *RayPass) Close() {
	if p == nil || p.owner == nil {
		return
	}
	p.releaseTargets()
	p.owner.retirePipeline(p.query)
	p.owner.retirePipeline(p.resolve)
	p.owner.retire(p.trace.state)
	p.owner.retire(p.trace.table)
	*p = RayPass{}
}

func (d *Device) rayKernel(code []byte) (pipeline, error) {
	if len(code) == 0 {
		return pipeline{}, errors.New("D3D12 missing ray query kernel")
	}
	ranges := [...]descriptorRange{
		{count: 4}, // t0..3
		{kind: 1, register: 2, count: 1, offset: 4}, // u2
	}
	params := [...]rootParameter{
		{count: uint32(len(ranges)), ranges: &ranges[0]},
		{kind: 2},            // b0 settings
		{kind: 2, count: 6},  // b6 lighting
		{kind: 3, count: 10}, // t10 TLAS
		{kind: 3, count: 7},  // t7 masks
		{kind: 3, count: 8},  // t8 per-instance records
		{kind: 3, count: 9},  // t9 material atlas
		{kind: 3, count: 11}, // t11 mesh data
		{kind: 3, count: 4},  // t4 previous history
		{kind: 4, count: 3},  // u3 packed signal
		{kind: 4, count: 5},  // u5 next history
	}
	root, err := d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0]})
	if err != nil {
		return pipeline{}, err
	}
	p := pipeline{signature: root}
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	hr, _, _ := syscall.SyscallN(method(d.device, 11), d.device, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&p.state)))
	if err := check(hr, "D3D12 ray query pipeline"); err != nil {
		p.close()
		return pipeline{}, err
	}
	return p, nil
}

// Full-size storage survives changes in temporal scale. Signal and next
// remain statically referenced in the unfiltered shader, so bind a small
// scratch allocation until the first filtered frame.
func (p *RayPass) targets(w, h int, filtered bool) error {
	if p.output.width != w || p.output.height != h {
		p.releaseTargets()
		desc := resourceDesc{dimension: 3, width: uint64(w), height: uint32(h), depthOrArraySize: 1, mipLevels: 1, format: worldFormats[0], sampleCount: 1, flags: 4}
		image, err := p.owner.newResource(heapDefault, desc, targetRead, 0)
		if err != nil {
			return err
		}
		p.output = Texture{owner: p.owner, image: image, width: w, height: h, format: desc.format, linear: true, levels: 1}
	}
	if p.history[0].resource == 0 && filtered {
		p.owner.retire(p.signal.resource)
		p.signal = cameraBuffer{}
		if err := p.owner.cameraStorage(&p.signal, w*h*4); err != nil {
			return err
		}
		for i := range p.history {
			if err := p.owner.cameraStorage(&p.history[i], w*h*8); err != nil {
				p.releaseTargets()
				return err
			}
		}
	} else if p.signal.resource == 0 {
		return p.owner.cameraStorage(&p.signal, 512)
	}
	return nil
}

// TraceRays records into the current direct list, preserving targetRead on
// the inputs and returning the resolved RGBA16F result in that same state.
func (d *Device) TraceRays(p *RayPass, f *RayFrame) (*Texture, error) {
	w, h := d.WorldSize()
	if !d.recording || d.dxr.list == 0 || p == nil || f == nil || (p.owner != nil && p.owner != d) ||
		f.Scene.TLAS == nil || f.Scene.TLAS.Address() == 0 || !validSize(w, h) || !validSize(f.Width, f.Height) ||
		f.Width > w || f.Height > h || uint(f.Slot) > 1 || len(f.Push) != 80 || len(f.FilterPush) != 0 && len(f.FilterPush) != 80 ||
		len(f.Lighting) == 0 || len(f.Lighting) > 65536 {
		return nil, errors.New("invalid D3D12 ray frame")
	}
	for _, t := range f.Textures {
		if t == nil || t.owner != d || t.image == 0 || t.image == p.output.image || t.width < f.Width || t.height < f.Height {
			return nil, errors.New("invalid D3D12 ray input")
		}
	}
	if p.owner == nil {
		query, err := d.rayKernel(f.Compute)
		if err != nil {
			return nil, err
		}
		p.owner, p.query = d, query
	}
	p.dedicated = false
	if len(f.Library) > 0 && p.failure == "" {
		if p.trace.state == 0 {
			state, err := d.newRayState(p.query.signature, f.Library)
			if err != nil {
				p.failure = "dedicated pipeline initialization failed: " + err.Error()
				slog.Warn("D3D12 ray pipeline unavailable, using inline queries", "error", err)
			} else {
				p.trace = state
			}
		}
		p.dedicated = p.trace.state != 0
	}
	filtered := len(f.FilterPush) != 0
	if len(f.GridPush) != 0 && (!filtered || len(f.GridPush) != 80 || len(f.Resolve) == 0 ||
		f.TraceWidth <= 0 || f.TraceHeight <= 0 || f.TraceWidth > f.Width || f.TraceHeight > f.Height) {
		return nil, errors.New("invalid ray display grid")
	}
	if filtered && len(f.Resolve) > 0 && p.resolve.state == 0 {
		resolve, err := d.rayKernel(f.Resolve)
		if err != nil {
			return nil, err
		}
		p.resolve = resolve
	}
	if err := p.targets(w, h, filtered); err != nil {
		return nil, err
	}
	push, err := d.stage(f.Push)
	if err != nil {
		return nil, err
	}
	lighting, err := d.stage(f.Lighting)
	if err != nil {
		return nil, err
	}
	var filter, grid uintptr
	if len(f.GridPush) != 0 {
		if grid, err = d.stage(f.GridPush); err != nil {
			return nil, err
		}
	}
	if filtered {
		if filter, err = d.stage(f.FilterPush); err != nil {
			return nil, err
		}
	}
	// Root descriptors cannot be null, even for disabled effects.
	zero, err := d.stage(nil)
	if err != nil {
		return nil, err
	}
	page, err := d.tablesFor(5)
	if err != nil {
		return nil, err
	}
	offset := uintptr(page.used) * page.step[0]
	page.used += 5
	for i, t := range f.Textures {
		srv := shaderView{format: t.format, dimension: view2D, mapping: 5768, data: [6]uint32{0, 1}}
		syscall.SyscallN(method(d.device, 18), d.device, t.image, uintptr(unsafe.Pointer(&srv)), page.cpu[0]+offset+uintptr(i)*page.step[0])
	}
	// Default UAV matches the output texture's single typed mip.
	scalarCall(d.device, 19, p.output.image, 0, 0, page.cpu[0]+offset+4*page.step[0])
	raw := p.signal.resource
	prev, next := zero, scalarCall(raw, 11)+256
	if p.history[0].resource != 0 {
		prev = scalarCall(p.history[f.Slot^1].resource, 11)
		next = scalarCall(p.history[f.Slot].resource, 11)
		d.transition(p.history[f.Slot].resource, targetRead, uavState)
	}
	d.transition(raw, targetRead, uavState)
	d.transition(p.output.image, targetRead, uavState)
	d.graphics.unbind()
	syscall.SyscallN(method(d.list, 28), d.list, 1, uintptr(unsafe.Pointer(&page.heaps[0])))
	scalarCall(d.list, 29, p.query.signature)
	scalarCall(d.list, 31, 0, page.gpu[0]+offset)
	scalarCall(d.list, 37, 1, push)
	scalarCall(d.list, 37, 2, lighting)
	scene := &f.Scene
	for i, addr := range [...]uintptr{scene.TLAS.Address(), scene.Masks, scene.HitData, scene.HitTexels, scene.MeshWords, prev} {
		if addr == 0 {
			addr = zero
		}
		scalarCall(d.list, 39, uintptr(i+3), addr)
	}
	scalarCall(d.list, 41, 9, scalarCall(raw, 11))
	scalarCall(d.list, 41, 10, next)
	tw, th := f.Width, f.Height
	if filtered && f.TraceWidth > 0 && f.TraceHeight > 0 && f.TraceWidth <= tw && f.TraceHeight <= th {
		tw, th = f.TraceWidth, f.TraceHeight
	}
	if p.dedicated {
		p.trace.record(d.dxr.list, tw, th)
	} else {
		scalarCall(d.list, 25, p.query.state)
		scalarCall(d.list, 14, uintptr((tw+7)/8), uintptr((th+7)/8), 1)
	}
	if filtered {
		// The second dispatch consumes the first dispatch's raw UAV.
		d.particleBarrier(raw)
		if p.resolve.state != 0 {
			scalarCall(d.list, 25, p.resolve.state)
		} else if p.dedicated {
			scalarCall(d.list, 25, p.query.state)
		}
		if len(f.GridPush) != 0 {
			scalarCall(d.list, 37, 1, grid)
			scalarCall(d.list, 14, uintptr((tw+7)/8), uintptr((th+7)/8), 1)
			d.particleBarrier(p.history[f.Slot].resource)
		}
		scalarCall(d.list, 37, 1, filter)
		scalarCall(d.list, 14, uintptr((f.Width+7)/8), uintptr((f.Height+7)/8), 1)
	}
	if p.history[0].resource != 0 {
		d.transition(p.history[f.Slot].resource, uavState, targetRead)
	}
	d.transition(raw, uavState, targetRead)
	d.transition(p.output.image, uavState, targetRead)
	return &p.output, nil
}
