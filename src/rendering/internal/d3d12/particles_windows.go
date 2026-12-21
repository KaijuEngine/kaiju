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
	spriteOffset     = 32 // draw indexed arguments, then padding
	dispatchOffset   = 20 // scheduler writes XYZ after five reserved words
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
	single         ParticleBatch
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
	if name == pagedVisibilityModule {
		params = []rootParameter{{kind: 4}, {kind: 2, count: 1, space: 1},
			{kind: 3, count: dxil.Register(1)}, {kind: 3, count: dxil.Register(3)}}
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
	owner                                      *Device
	input, output, state, dispatch             uintptr
	inputBytes, size                           uint32
	inputGPU, outputGPU, stateGPU, dispatchGPU uintptr
	ready, queued                              bool
}

func (p *Particles) Close() {
	p.owner.retire(p.input)
	p.owner.retire(p.output)
	p.owner.retire(p.state)
	p.owner.retire(p.dispatch)
	*p = Particles{}
}

func (d *Device) NewParticles(input, output, state int, scheduled bool) (*Particles, error) {
	if input <= 0 || output <= spriteOffset || state <= 0 || max(input, output, state) > 1<<29 {
		return nil, errors.New("invalid particle storage size")
	}
	p := &Particles{owner: d, inputBytes: uint32(input), size: uint32(output)}
	for _, r := range []struct {
		buffer *uintptr
		bytes  int
	}{{&p.input, input}, {&p.output, output}, {&p.state, state}, {&p.dispatch, spriteOffset}} {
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
	p.inputGPU, p.outputGPU, p.stateGPU = scalarCall(p.input, 11), scalarCall(p.output, 11), scalarCall(p.state, 11)
	if scheduled {
		p.dispatchGPU = scalarCall(p.dispatch, 11)
	}
	return p, nil
}

type ParticleUpdate struct {
	Offset int // 32-bit words
	Words  []uint32
}

const CulledEventModule = "vfx_event_cull.comp.spv"

// ParticleCamera is the packed view and projection followed by raster size.
type ParticleCamera struct {
	Matrices [128]byte
	Extent   [2]float32
}

type ParticleStep struct {
	X, Y, Control uint32
	Camera        *ParticleCamera
}

func (d *Device) particleBarrier(buffer uintptr) {
	barrier := particleTransition{kind: 2, resource: buffer}
	syscall.SyscallN(method(d.list, 26), d.list, 1, uintptr(unsafe.Pointer(&barrier)))
}

// ParticleBatch groups independent emitters within a pass. QueueParticles
// snapshots updates and steps immediately. Flush before drawing the results
// or closing any of the queued particle buffers.
type ParticleBatch struct {
	barrierBatch
	jobs   []particleJob
	copies []particleCopy
	steps  []particleDispatch
}
type particleJob struct {
	p          *Particles
	kernel     pipeline
	first, end int
	depth      particleDepth
}
type particleCopy struct {
	dst, dstOffset, src, srcOffset, bytes uintptr
}
type particleDispatch struct {
	ParticleStep
	controlGPU uintptr
}
type particleDepth struct {
	image        uintptr
	heaps        [2]uintptr
	srv, sampler uintptr
}

// D3D12_RESOURCE_BARRIER with either the transition or UAV union member.
type particleTransition struct {
	kind, flags                uint32
	resource                   uintptr
	subresource, before, after uint32
}

type barrierBatch struct{ barriers []particleTransition }

func (b *barrierBatch) transition(resource uintptr, before, after uint32) {
	b.barriers = append(b.barriers, particleTransition{resource: resource, subresource: ^uint32(0), before: before, after: after})
}
func (b *barrierBatch) synchronize(resource uintptr) {
	b.barriers = append(b.barriers, particleTransition{kind: 2, resource: resource})
}

func (b *barrierBatch) apply(list uintptr) {
	if len(b.barriers) > 0 {
		syscall.SyscallN(method(list, 26), list, uintptr(len(b.barriers)), uintptr(unsafe.Pointer(&b.barriers[0])))
		b.barriers = b.barriers[:0]
	}
}

func (d *Device) particleDepth(depth *Texture) (particleDepth, error) {
	if depth == nil || depth.image == 0 {
		return particleDepth{}, errors.New("D3D12 missing opaque depth snapshot")
	}
	page, err := d.tablesFor(1)
	if err != nil {
		return particleDepth{}, err
	}
	i := uintptr(page.used)
	page.used++
	view := shaderView{format: 41, dimension: view2D, mapping: 5768, data: [6]uint32{0, 1}}
	sam := samplerDescription{u: 3, v: 3, w: 3, anisotropy: 1, compare: 8}
	texOff, samOff := i*page.step[0], i*page.step[1]
	syscall.SyscallN(method(d.device, 18), d.device, depth.image, uintptr(unsafe.Pointer(&view)), page.cpu[0]+texOff)
	syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sam)), page.cpu[1]+samOff)
	return particleDepth{depth.image, page.heaps, page.gpu[0] + texOff, page.gpu[1] + samOff}, nil
}

// SimulateParticles records a single emitter without a surrounding batch.
func (d *Device) SimulateParticles(p *Particles, kernel string, indices uint32, updates []ParticleUpdate, steps []ParticleStep, depth *Texture) error {
	batch := &d.graphics.indirect.single
	if err := d.QueueParticles(batch, p, kernel, indices, updates, steps, depth); err != nil {
		return err
	}
	return d.FlushParticles(batch)
}

func (d *Device) QueueParticles(batch *ParticleBatch, p *Particles, kernel string, indices uint32, updates []ParticleUpdate, steps []ParticleStep, depth *Texture) error {
	if !d.recording || batch == nil || p == nil || p.owner != d || p.output == 0 || p.queued || indices == 0 || len(steps) == 0 || (len(batch.jobs) > 0 && batch.jobs[0].p.owner != d) {
		return errors.New("invalid particle dispatch")
	}
	for _, s := range steps {
		if (kernel == CulledEventModule) != (s.Camera != nil) || s.X == 0 || s.Y == 0 || s.X > 65535 || s.Y > 65535 {
			return errors.New("invalid particle group count")
		}
	}
	for _, u := range updates {
		if u.Offset < 0 || len(u.Words) == 0 || u.Offset > int(p.inputBytes/4)-len(u.Words) {
			return errors.New("invalid VFX input upload")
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
	job := particleJob{p: p, kernel: d.graphics.indirect.states[kernel], first: len(batch.steps), end: len(batch.steps) + len(steps)}
	if kernel == depthModule {
		if n := len(batch.jobs); n > 0 && depth != nil && depth.image != 0 && batch.jobs[n-1].depth.image == depth.image {
			job.depth = batch.jobs[n-1].depth
		} else {
			var err error
			if job.depth, err = d.particleDepth(depth); err != nil {
				return err
			}
		}
	}
	header := [8]uint32{indices}
	page, offset, err := d.stageRange(unsafe.Slice((*byte)(unsafe.Pointer(&header)), spriteOffset))
	if err != nil {
		return err
	}
	copies := append(batch.copies, particleCopy{p.output, 0, page.resource, uintptr(offset), spriteOffset})
	for _, u := range updates {
		src := unsafe.Slice((*byte)(unsafe.Pointer(&u.Words[0])), len(u.Words)*4)
		page, offset, err := d.stageRange(src)
		if err != nil {
			return err
		}
		copies = append(copies, particleCopy{p.input, uintptr(u.Offset * 4), page.resource, uintptr(offset), uintptr(len(src))})
	}
	dispatches := batch.steps
	for _, step := range steps {
		var control uintptr
		if step.Camera != nil {
			control, err = d.stage(unsafe.Slice((*byte)(unsafe.Pointer(step.Camera)), unsafe.Sizeof(*step.Camera)))
			if err != nil {
				return err
			}
		} else if n := len(dispatches); n > 0 && dispatches[n-1].Camera == nil && dispatches[n-1].Control == step.Control {
			control = dispatches[n-1].controlGPU
		} else {
			control, err = d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&step.Control)), 4))
			if err != nil {
				return err
			}
		}
		dispatches = append(dispatches, particleDispatch{step, control})
	}
	batch.copies, batch.steps = copies, dispatches
	batch.jobs = append(batch.jobs, job)
	p.queued = true
	return nil
}

// FlushParticles batches barriers at producer/consumer boundaries, so the GPU
// can run independent workgroups across emitters without per-emitter stalls.
func (d *Device) FlushParticles(b *ParticleBatch) error {
	if b == nil {
		return errors.New("invalid particle batch")
	}
	if len(b.jobs) == 0 {
		return nil
	}
	if !d.recording || b.jobs[0].p.owner != d {
		return errors.New("invalid particle batch owner")
	}
	d.graphics.unbind()
	d.uploadParticles(b)
	d.dispatchParticles(b)
	for _, j := range b.jobs {
		b.transition(j.p.output, uavState, indirectRead)
		j.p.queued = false
		j.p.ready = true
	}
	b.apply(d.list)
	clear(b.jobs)
	b.jobs, b.copies, b.steps = b.jobs[:0], b.copies[:0], b.steps[:0]
	return nil
}

func (d *Device) uploadParticles(b *ParticleBatch) {
	for _, j := range b.jobs {
		p := j.p
		if p.ready {
			b.transition(p.input, computeRead, resourceCopyDest)
			b.transition(p.output, indirectRead, resourceCopyDest)
		}
	}
	b.apply(d.list)
	for _, region := range b.copies {
		scalarCall(d.list, 15, region.dst, region.dstOffset, region.src, region.srcOffset, region.bytes)
	}
	scheduled := false
	for _, j := range b.jobs {
		p := j.p
		b.transition(p.output, resourceCopyDest, uavState)
		if p.ready {
			b.synchronize(p.state)
		} else {
			b.transition(p.state, resourceCopyDest, uavState)
		}
		if p.dispatch != 0 {
			scheduled = true
			b.transition(p.input, resourceCopyDest, uavState)
			if p.ready {
				b.transition(p.dispatch, indirectArgument, uavState)
			} else {
				b.transition(p.dispatch, resourceCopyDest, uavState)
			}
		} else {
			b.transition(p.input, resourceCopyDest, computeRead)
		}
	}
	b.apply(d.list)
	if scheduled {
		s := d.graphics.indirect.states[scheduleModule]
		scalarCall(d.list, 25, s.state)
		scalarCall(d.list, 29, s.signature)
		for _, j := range b.jobs {
			p := j.p
			if p.dispatch == 0 {
				continue
			}
			// The scheduler only writes bytes 20..31 of its second UAV.
			// Bind a dedicated command buffer so the simulation can write
			// sprite data while ExecuteIndirect reads the launch dimensions.
			scalarCall(d.list, 41, 0, p.inputGPU)
			scalarCall(d.list, 41, 1, p.dispatchGPU)
			scalarCall(d.list, 14, 1, 1, 1)
			b.transition(p.input, uavState, computeRead)
			b.transition(p.dispatch, uavState, indirectArgument)
		}
		b.apply(d.list)
	}
}

func (d *Device) dispatchParticles(b *ParticleBatch) {
	var current pipeline
	var depth particleDepth
	for _, j := range b.jobs {
		p := j.p
		if current != j.kernel {
			current = j.kernel
			scalarCall(d.list, 25, current.state)
			scalarCall(d.list, 29, current.signature)
			depth = particleDepth{}
		}
		scalarCall(d.list, 39, 0, p.inputGPU)
		scalarCall(d.list, 41, 1, p.outputGPU)
		scalarCall(d.list, 41, 2, p.stateGPU)
		if j.depth.image != 0 && depth != j.depth {
			depth = j.depth
			syscall.SyscallN(method(d.list, 28), d.list, 2, uintptr(unsafe.Pointer(&depth.heaps[0])))
			scalarCall(d.list, 31, 4, depth.srv)
			scalarCall(d.list, 31, 5, depth.sampler)
		}
		for i, step := range b.steps[j.first:j.end] {
			if i > 0 {
				// Only steps within this emitter depend on one another.
				b.synchronize(p.output)
				b.synchronize(p.state)
				b.apply(d.list)
			}
			scalarCall(d.list, 37, 3, step.controlGPU)
			if p.dispatch != 0 {
				scalarCall(d.list, 59, d.graphics.indirect.dispatch, 1, p.dispatch, dispatchOffset, 0, 0)
			} else {
				scalarCall(d.list, 14, uintptr(step.X), uintptr(step.Y), 1)
			}
		}
	}
}

func (d *Device) DrawParticles(program *Program, mesh *Mesh, particles *Particles, stride uint32, b Bindings) error {
	if mesh == nil || mesh.indexCount == 0 || particles == nil || !particles.ready || particles.queued {
		return errors.New("invalid indirect particle draw")
	}
	stream := indirectDraw{buffer: particles.output, instances: spriteOffset, size: particles.size - spriteOffset}
	return d.drawProgram(program, mesh, nil, stride, b, &stream)
}
