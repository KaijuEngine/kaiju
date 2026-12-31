//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

// One chain per render view. Exposure history alternates between two buffers.
// Camera images share one larger UAV; the common camera planner assigns the
// scratch and history ranges for each dispatch.
type CameraChain struct {
	owner         *Device
	width, height int
	meter, bloom  bool
	post          [2]cameraBuffer
	scratch       cameraBuffer
	exposure      pipeline
	shafts        pipeline
	prefix        uint32
	steps         []pipeline
}

type cameraBuffer struct {
	resource uintptr
	bytes    uint32
}
type CameraPush [18]uint32

func (c *CameraChain) Close() {
	if c == nil {
		return
	}
	for _, buf := range c.post {
		c.owner.retire(buf.resource)
	}
	c.owner.retire(c.scratch.resource)
	c.owner.retirePipeline(c.exposure)
	c.owner.retirePipeline(c.shafts)
	for _, p := range c.steps {
		c.owner.retirePipeline(p)
	}
	*c = CameraChain{}
}

func (d *Device) WorldSize() (int, int) { return d.targetWidth, d.targetHeight }

func (d *Device) NewCameraChain(meter, bloom, shafts, history, accumulate bool, codes [][]byte) (*CameraChain, error) {
	w, h := d.WorldSize()
	if !d.recording || !validSize(w, h) || len(codes) == 0 && !meter && !bloom && !shafts {
		return nil, errors.New("invalid D3D12 camera configuration")
	}
	c := &CameraChain{owner: d, width: w, height: h, meter: meter, bloom: bloom}
	// Scattering and depth precede the single exposure word and optional bloom.
	quarter := ((w + 3) / 4) * ((h + 3) / 4)
	postSize := 4
	if shafts {
		p, err := d.cameraKernel(dxil.LookupName("atmosphere.comp.spv"), 1, 4)
		if err != nil {
			return nil, err
		}
		c.shafts = p
		c.prefix = uint32(2 * quarter)
		postSize += 8 * quarter
	}
	if bloom {
		postSize += 8 * quarter
	}
	for i := range c.post {
		if err := d.cameraStorage(&c.post[i], max(postSize, 16)); err != nil {
			c.Close()
			return nil, err
		}
	}
	if meter || bloom {
		p, err := d.cameraKernel(dxil.LookupName("post.comp.spv"), 0, 1)
		if err != nil {
			c.Close()
			return nil, err
		}
		c.exposure = p
	}
	if len(codes) > 0 {
		images := 2
		if len(codes) == 1 {
			images = 1
		}
		if history {
			images = 3
		}
		bytesPerPixel := 8 * images
		if accumulate {
			bytesPerPixel += 28
		} // eight RGB8 samples and packed outline coverage
		if err := d.cameraStorage(&c.scratch, bytesPerPixel*w*h); err != nil {
			c.Close()
			return nil, err
		}
		stock := dxil.LookupName("camera.comp.spv")
		for _, code := range codes {
			if code == nil {
				code = stock
			}
			p, err := d.cameraKernelWithHistory(code, 1, 4, true)
			if err != nil {
				c.Close()
				return nil, err
			}
			c.steps = append(c.steps, p)
		}
	}
	return c, nil
}

func (d *Device) cameraStorage(buf *cameraBuffer, size int) error {
	if size > 1<<30 {
		return errors.New("D3D12 camera image buffer exceeds 1 GiB")
	}
	r, err := d.newResource(heapDefault, resourceDesc{dimension: 1, width: uint64(size), height: 1, depthOrArraySize: 1, mipLevels: 1, sampleCount: 1, layout: 1, flags: 4}, targetRead, 0)
	if err != nil {
		return err
	}
	buf.resource, buf.bytes = r, uint32(size)
	return nil
}

// The stock meter and camera shaders use consecutive image, SRV and UAV
// bindings, with one extra b0 global block for the camera shader.
func (d *Device) cameraKernel(code []byte, first, count uint32) (pipeline, error) {
	return d.cameraKernelWithHistory(code, first, count, false)
}

func (d *Device) cameraKernelWithHistory(code []byte, first, count uint32, history bool) (pipeline, error) {
	if len(code) == 0 {
		return pipeline{}, errors.New("missing D3D12 camera kernel")
	}
	params := []rootParameter{
		{kind: 2}, {kind: 2, space: 1},
		{kind: 3, count: dxil.Register(first + 1)},
		{kind: 4, count: dxil.Register(first + 2)},
		{count: 1, ranges: &descriptorRange{count: count, register: dxil.Register(first)}},
		{count: 1, ranges: &descriptorRange{kind: 3, count: count, register: dxil.Register(first)}},
		{kind: 3, count: dxil.Register(4)},
	}
	if !history {
		params = params[:6]
	}
	root, err := d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0]})
	if err != nil {
		return pipeline{}, err
	}
	p := pipeline{signature: root}
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	hr := call(d.device, 11, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&p.state)))
	if err := check(hr, "D3D12 camera pipeline"); err != nil {
		p.close()
		return pipeline{}, err
	}
	return p, nil
}

// Post dispatch settings are frozen before recording, including the frame's
// shared UBO, alternating history slot and packed CameraPass push constants.
type CameraFrame struct {
	Temporal         *History
	TemporalSlot     int
	MarkPass         func(string)
	Chain            *CameraChain
	Slot             int
	Threshold, Blend float32
	Steps            []CameraPush
	Shadows          [3]*Texture
	Shafts           CameraPush
}

func (d *Device) dispatchCamera(textures []*Texture, globals []byte, f *CameraFrame) (*cameraBuffer, error) {
	c := f.Chain
	if c == nil || !d.recording || c.width != d.targetWidth || c.height != d.targetHeight || f.Slot < 0 || f.Slot > 1 || len(c.steps) != len(f.Steps) {
		return nil, errors.New("invalid D3D12 camera frame")
	}
	ubo, err := d.stageGlobals(globals)
	if err != nil {
		return nil, err
	}
	count := 4
	if c.prefix > 0 {
		for _, shadow := range f.Shadows {
			if shadow == nil || !shadow.depthSRV || shadow.image == 0 {
				return nil, errors.New("missing D3D12 shaft shadow map")
			}
		}
		count = 8
	}
	page, err := d.tablesFor(count)
	if err != nil {
		return nil, err
	}
	srvStep, smpStep := page.step[0], page.step[1]
	offset := uintptr(page.used)
	page.used += count
	for i := range uintptr(count) {
		tex := textures[min(i, uintptr(len(textures)-1))]
		if i == 4 {
			tex = textures[1]
		} else if i > 4 {
			tex = f.Shadows[i-5]
		}
		desc := shaderView{format: tex.format, dimension: view2D, mapping: 5768, data: [6]uint32{0, 1}}
		sampler := samplerDescription{filter: 0x15, u: 3, v: 3, w: 3, anisotropy: 1, compare: 8, maxLOD: math.MaxFloat32}
		if tex.depthSRV {
			desc.format = 41
			sampler.filter = 0
		}
		syscall.SyscallN(method(d.device, 18), d.device, tex.image, uintptr(unsafe.Pointer(&desc)), page.cpu[0]+(offset+i)*srvStep)
		syscall.SyscallN(method(d.device, 22), d.device, uintptr(unsafe.Pointer(&sampler)), page.cpu[1]+(offset+i)*smpStep)
	}
	d.graphics.unbind()
	syscall.SyscallN(method(d.list, 28), d.list, 2, uintptr(unsafe.Pointer(&page.heaps[0])))
	srv := page.gpu[0] + offset*srvStep
	smp := page.gpu[1] + offset*smpStep
	dispatch := func(p pipeline, push CameraPush, src, dst uintptr, x, y int) error {
		constants, err := d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&push)), unsafe.Sizeof(push)))
		if err != nil {
			return err
		}
		scalarCall(d.list, 25, p.state)
		scalarCall(d.list, 29, p.signature)
		scalarCall(d.list, 37, 0, ubo)
		scalarCall(d.list, 37, 1, constants)
		scalarCall(d.list, 39, 2, scalarCall(src, 11))
		scalarCall(d.list, 41, 3, scalarCall(dst, 11))
		var base uintptr
		if p.state == c.shafts.state {
			base = 4
		}
		scalarCall(d.list, 31, 4, srv+base*srvStep)
		scalarCall(d.list, 31, 5, smp+base*smpStep)
		if p.state != c.shafts.state && p.state != c.exposure.state {
			history := src
			if f.Temporal != nil {
				history = f.Temporal.slots[f.TemporalSlot].resource
			}
			scalarCall(d.list, 39, 6, scalarCall(history, 11))
		}
		scalarCall(d.list, 14, uintptr(x), uintptr(y), 1)
		return nil
	}
	post := &c.post[f.Slot]
	if c.prefix > 0 {
		d.transition(post.resource, targetRead, uavState)
		err := dispatch(c.shafts, f.Shafts, c.post[f.Slot^1].resource, post.resource, (c.width+31)/32, (c.height+31)/32)
		d.transition(post.resource, uavState, targetRead)
		if err != nil {
			return nil, err
		}
	}
	if c.meter || c.bloom {
		push := CameraPush{c.prefix, 0, math.Float32bits(f.Blend), math.Float32bits(f.Threshold)}
		if c.meter {
			push[1] = 1
		}
		gx, gy := 1, 1
		if c.bloom {
			gx += (c.width + 31) / 32
			gy = (c.height + 31) / 32
		}
		d.transition(post.resource, targetRead, uavState)
		err := dispatch(c.exposure, push, c.post[f.Slot^1].resource, post.resource, gx, gy)
		d.transition(post.resource, uavState, targetRead)
		if err != nil {
			return nil, err
		}
	}
	if len(c.steps) == 0 {
		return post, nil
	}
	scratch := c.scratch.resource
	d.transition(scratch, targetRead, uavState)
	defer d.transition(scratch, uavState, targetRead)
	for i, p := range c.steps {
		if i == 0 && len(textures) > 3 {
			f.Steps[i][3] = 1
		}
		if i > 0 {
			d.particleBarrier(scratch)
		}
		if err := dispatch(p, f.Steps[i], post.resource, scratch, (c.width+7)/8, (c.height+7)/8); err != nil {
			return nil, err
		}
	}
	return &c.scratch, nil
}
