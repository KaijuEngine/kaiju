//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

var iidCommandSignature = guid("c36a797c-ec80-4f0a-8985-a7b2475082d1")

func (t *Texture) Dimensions() (int, int) { return t.width, t.height }

const (
	spriteOffset     = 32 // draw indexed arguments, then dispatch arguments
	indirectArgument = 0x200
	indirectRead     = indirectArgument | 1
	uavState         = 8
	computeRead      = 0x40
	scheduleModule   = "vfx_schedule.comp.spv"
	depthModule      = "vfx_depth.comp.spv"
)

type indirectCache struct {
	draw, dispatch uintptr
	states         map[string]pipeline
}

func (c *indirectCache) close() {
	release(c.draw)
	release(c.dispatch)
	for _, p := range c.states {
		p.close()
	}
}

func (d *Device) commandSignature(kind, stride uint32) (uintptr, error) {
	arg := [4]uint32{kind}
	desc := struct {
		stride, count uint32
		arg           *[4]uint32
		mask          uint32
	}{stride: stride, count: 1, arg: &arg}
	var sig uintptr
	hr := call(d.device, 41, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(iidCommandSignature)), uintptr(unsafe.Pointer(&sig)))
	return sig, check(hr, "CreateCommandSignature")
}

// PrepareParticles lets the effect pool select CPU fallback before capture
// if the chosen compute kernel or indirect command type isn't available.
func (d *Device) PrepareParticles(name string) error {
	return d.prepareIndirect(name)
}

func (d *Device) prepareIndirect(name string) error {
	c := &d.graphics.indirect
	if _, ok := c.states[name]; ok {
		return nil
	}
	var err error
	if c.draw == 0 {
		c.draw, err = d.commandSignature(1, 20)
		if err != nil {
			return err
		}
	}
	if name == scheduleModule && c.dispatch == 0 {
		c.dispatch, err = d.commandSignature(2, 12)
		if err != nil {
			return err
		}
	}
	code := dxil.LookupName(name)
	if len(code) == 0 {
		return errors.New("D3D12 missing indirect kernel " + name)
	}
	// The simulation reads a raw input buffer, writes compacted instance
	// records and retains state. The scheduler writes the input instead.
	params := []rootParameter{{kind: 3}, {kind: 4, count: dxil.Register(1)}, {kind: 4, count: dxil.Register(2)}, {kind: 2, space: 1}}
	if name == visibilityModule {
		params = []rootParameter{{kind: 4}, {kind: 2, count: 1, space: 1}}
	}
	if name == scheduleModule {
		params[0].kind = 4
	}
	if name == depthModule {
		for _, kind := range []uint32{0, 3} {
			r := &descriptorRange{kind: kind, count: 1, register: dxil.Register(3)}
			params = append(params, rootParameter{count: 1, ranges: r})
		}
	}
	root, err := d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0]})
	if err != nil {
		return err
	}
	p := pipeline{signature: root}
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	hr := call(d.device, 11, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&p.state)))
	if err := check(hr, "CreateComputePipelineState "+name); err != nil {
		p.close()
		return err
	}
	if c.states == nil {
		c.states = make(map[string]pipeline)
	}
	c.states[name] = p
	return nil
}

type Particles struct {
	input, output, state, dispatch uintptr
	inputBytes, size               uint32
	ready                          bool
}

func (p *Particles) Close() {
	release(p.input)
	release(p.output)
	release(p.state)
	release(p.dispatch)
	*p = Particles{}
}

func (d *Device) NewParticles(input, output, state int, scheduled bool) (*Particles, error) {
	if input <= 0 || output <= spriteOffset || state <= 0 || max(input, output, state) > 1<<29 {
		return nil, errors.New("invalid particle storage size")
	}
	p := &Particles{inputBytes: uint32(input), size: uint32(output)}
	for _, r := range []struct {
		buffer *uintptr
		bytes  int
	}{{&p.input, input}, {&p.output, output}, {&p.state, state}, {&p.dispatch, 12}} {
		if r.buffer == &p.dispatch && !scheduled {
			continue
		}
		var err error
		*r.buffer, err = d.newResource(heapDefault, resourceDesc{
			dimension: 1, width: uint64(r.bytes), height: 1, depthOrArraySize: 1, mipLevels: 1, sampleCount: 1, layout: 1, flags: 4,
		}, resourceCopyDest, 0)
		if err != nil {
			p.Close()
			return nil, err
		}
	}
	return p, nil
}

type ParticleUpdate struct {
	Offset int // 32-bit words
	Words  []uint32
}

type ParticleStep struct {
	X, Y, Control uint32
}

func (d *Device) particleBarrier(buffer uintptr) {
	barrier := struct {
		kind, flags uint32
		resource    uintptr
		_           [2]uintptr
	}{kind: 2, resource: buffer}
	syscall.SyscallN(method(d.list, 26), d.list, 1, uintptr(unsafe.Pointer(&barrier)))
}

func (d *Device) particleDepth(depth *Texture) error {
	if depth == nil || depth.image == 0 {
		return errors.New("D3D12 missing opaque depth snapshot")
	}
	page, err := d.tablesFor(1)
	if err != nil {
		return err
	}
	i := uintptr(page.used)
	page.used++
	view := shaderView{format: 41, dimension: view2D, mapping: 5768, data: [6]uint32{0, 1}}
	sam := samplerDescription{u: 3, v: 3, w: 3, anisotropy: 1, compare: 8}
	texOff, samOff := i*scalarCall(d.device, 15, 0), i*scalarCall(d.device, 15, 1)
	syscall.SyscallN(method(d.device, 18), d.device, depth.image, uintptr(unsafe.Pointer(&view)), cpuStart(page.heaps[0])+texOff)
	syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sam)), cpuStart(page.heaps[1])+samOff)
	syscall.SyscallN(method(d.list, 28), d.list, 2, uintptr(unsafe.Pointer(&page.heaps[0])))
	scalarCall(d.list, 31, 4, gpuStart(page.heaps[0])+texOff)
	scalarCall(d.list, 31, 5, gpuStart(page.heaps[1])+samOff)
	return nil
}

// SimulateParticles records compute, optional scheduling and the transitions
// into a shared indirect argument and vertex buffer on the graphics queue.
func (d *Device) SimulateParticles(p *Particles, kernel string, indices uint32, updates []ParticleUpdate, steps []ParticleStep, depth *Texture) error {
	if !d.recording || p == nil || p.output == 0 || indices == 0 || len(steps) == 0 {
		return errors.New("invalid particle dispatch")
	}
	for _, s := range steps {
		if s.X == 0 || s.Y == 0 || s.X > 65535 || s.Y > 65535 {
			return errors.New("invalid particle group count")
		}
	}
	if err := d.PrepareParticles(kernel); err != nil {
		return err
	}
	if p.dispatch != 0 {
		if err := d.PrepareParticles(scheduleModule); err != nil {
			return err
		}
	}
	header := [8]uint32{indices}
	headPage, headOffset, err := d.stageRange(unsafe.Slice((*byte)(unsafe.Pointer(&header)), spriteOffset))
	if err != nil {
		return err
	}
	if p.ready {
		d.transition(p.input, computeRead, resourceCopyDest)
		d.transition(p.output, indirectRead, resourceCopyDest)
		d.particleBarrier(p.state)
		if p.dispatch != 0 {
			d.transition(p.dispatch, indirectArgument, resourceCopyDest)
		}
	} else {
		// A fresh committed resource is zero-filled by D3D12.
		d.transition(p.state, resourceCopyDest, uavState)
	}
	scalarCall(d.list, 15, p.output, 0, headPage.resource, uintptr(headOffset), spriteOffset)
	for _, u := range updates {
		if u.Offset < 0 || len(u.Words) == 0 || u.Offset > int(p.inputBytes/4)-len(u.Words) {
			return errors.New("invalid VFX input upload")
		}
		src := unsafe.Slice((*byte)(unsafe.Pointer(&u.Words[0])), len(u.Words)*4)
		page, offset, err := d.stageRange(src)
		if err != nil {
			return err
		}
		scalarCall(d.list, 15, p.input, uintptr(u.Offset*4), page.resource, uintptr(offset), uintptr(len(src)))
	}
	d.transition(p.output, resourceCopyDest, uavState)
	c := &d.graphics.indirect
	if p.dispatch != 0 {
		s := c.states[scheduleModule]
		d.transition(p.input, resourceCopyDest, uavState)
		scalarCall(d.list, 25, s.state)
		scalarCall(d.list, 29, s.signature)
		scalarCall(d.list, 41, 0, scalarCall(p.input, 11))
		scalarCall(d.list, 41, 1, scalarCall(p.output, 11))
		scalarCall(d.list, 14, 1, 1, 1)
		// D3D12 cannot read indirect arguments from a UAV being written
		// by the same dispatch. Copy only the 12-byte scheduler command.
		d.transition(p.input, uavState, computeRead)
		d.transition(p.output, uavState, resourceCopySource)
		scalarCall(d.list, 15, p.dispatch, 0, p.output, 20, 12)
		d.transition(p.dispatch, resourceCopyDest, indirectArgument)
		d.transition(p.output, resourceCopySource, uavState)
	} else {
		d.transition(p.input, resourceCopyDest, computeRead)
	}
	s := c.states[kernel]
	scalarCall(d.list, 25, s.state)
	scalarCall(d.list, 29, s.signature)
	scalarCall(d.list, 39, 0, scalarCall(p.input, 11))
	scalarCall(d.list, 41, 1, scalarCall(p.output, 11))
	scalarCall(d.list, 41, 2, scalarCall(p.state, 11))
	if kernel == depthModule {
		if err := d.particleDepth(depth); err != nil {
			return err
		}
	}
	for i, step := range steps {
		if i > 0 {
			d.particleBarrier(0)
		}
		control, err := d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&step.Control)), 4))
		if err != nil {
			return err
		}
		scalarCall(d.list, 37, 3, control)
		if p.dispatch != 0 {
			scalarCall(d.list, 59, c.dispatch, 1, p.dispatch, 0, 0, 0)
		} else {
			scalarCall(d.list, 14, uintptr(step.X), uintptr(step.Y), 1)
		}
	}
	d.transition(p.output, uavState, indirectRead)
	p.ready = true
	return nil
}

func (d *Device) DrawParticles(program *Program, mesh *Mesh, particles *Particles, stride uint32, b Bindings) error {
	if mesh == nil || mesh.indexCount == 0 || particles == nil || !particles.ready {
		return errors.New("invalid indirect particle draw")
	}
	stream := indirectDraw{buffer: particles.output, instances: spriteOffset, size: particles.size - spriteOffset}
	return d.drawProgram(program, mesh, nil, stride, b, &stream)
}
