//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

// Cache attachments by view size. Transparent draws may temporarily replace
// the world attachments before resolving back into the HDR scene.
type screenPass struct {
	viewport   bool
	viewportPS []byte
	targets    map[[2]int]*screenTargets
	active     *screenTargets
	triangle   Mesh
	resolve    Program
}

type screenTargets struct {
	samples [4]*Texture
	heap    uintptr
	images  []Texture
	rtvs    []uintptr
	used    bool
}

func (t *screenTargets) close() {
	release(t.heap)
	for i := range t.images {
		t.images[i].Close()
	}
}
func (o *screenPass) close() {
	o.triangle.Close()
	for _, t := range o.targets {
		t.close()
	}
	*o = screenPass{}
}

// If a size was unused last frame, its last possible use was two frames
// ago. Begin has already waited for that frame's slot to retire.
func (o *screenPass) reset() {
	for size, t := range o.targets {
		if !t.used {
			t.close()
			delete(o.targets, size)
		}
		t.used = false
	}
}

func (d *Device) initScreenPass(o *screenPass, name string, vertices [3]Vertex, inputs []Input) error {
	vs, ps := dxil.LookupName(name+".vert.spv"), dxil.LookupName(name+".frag.spv")
	if len(vs) == 0 || len(ps) == 0 {
		return errors.New("D3D12 missing stock " + name + " shaders")
	}
	size := int(unsafe.Sizeof(vertices))
	buffer, err := d.buffer(size, heapUpload, resourceGenericRead)
	if err != nil {
		return err
	}
	dst, err := mapBuffer(buffer, size, false)
	if err != nil {
		release(buffer)
		return err
	}
	copy(dst, unsafe.Slice((*byte)(unsafe.Pointer(&vertices)), size))
	scalarCall(buffer, 9, 0, 0)
	o.triangle = Mesh{owner: d, buffer: buffer, address: scalarCall(buffer, 11), vertexCount: 3}
	o.resolve = Program{VS: vs, PS: ps, Inputs: inputs, Blend: true, NoDepthTest: true}
	o.targets = make(map[[2]int]*screenTargets)
	return nil
}

func (d *Device) beginOIT() error {
	o := &d.oit
	if o.active != nil {
		return nil
	}
	if o.targets == nil {
		vertices := [3]Vertex{
			{Position: [3]float32{-1, -1, 0}},
			{Position: [3]float32{3, -1, 0}},
			{Position: [3]float32{-1, 3, 0}},
		}
		if err := d.initScreenPass(o, "composite", vertices, []Input{{Format: 6}}); err != nil {
			return err
		}
	}
	return d.beginAttachments(o, []uint32{10, 54}, [][4]float32{{}, {1}})
}

// Refractors share an additive RG16F field per view. Keep the offsets
// separate from the HDR color so only the final compositor samples them.
func (d *Device) bindDistortion() error {
	o := &d.distortion
	if d.world.active == nil {
		return errors.New("D3D12 distortion requires a world pass")
	}
	if o.targets == nil {
		o.resolve.PS = dxil.LookupName("combine_distortion.frag.spv")
		if len(o.resolve.PS) == 0 {
			return errors.New("missing D3D12 distortion compositor")
		}
		o.targets = make(map[[2]int]*screenTargets)
	}
	if o.active == nil {
		return d.beginAttachments(o, []uint32{34}, [][4]float32{{}})
	}
	syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&o.active.rtvs[0])), 0, uintptr(unsafe.Pointer(&d.depthDSV)))
	return nil
}

func (d *Device) beginAttachments(o *screenPass, formats []uint32, clears [][4]float32) error {
	size := [2]int{d.targetWidth, d.targetHeight}
	t := o.targets[size]
	if t == nil {
		heap, err := d.descriptorHeap(2, uint32(len(formats)), 0)
		if err != nil {
			return err
		}
		t = &screenTargets{heap: heap, images: make([]Texture, len(formats)), rtvs: make([]uintptr, len(formats))}
		for i, format := range formats {
			desc := resourceDesc{dimension: 3, width: uint64(size[0]), height: uint32(size[1]), depthOrArraySize: 1, mipLevels: 1, format: format, sampleCount: 1, flags: 1}
			image, err := d.newResource(heapDefault, desc, targetRead, 0)
			if err != nil {
				t.close()
				return err
			}
			t.images[i] = Texture{owner: d, image: image, format: format, width: size[0], height: size[1]}
			t.rtvs[i] = cpuStart(heap) + uintptr(i)*scalarCall(d.device, 15, 2)
			scalarCall(d.device, 20, image, 0, t.rtvs[i])
		}
		o.targets[size] = t
	}
	t.used = true
	o.active = t
	for i := range t.images {
		d.transition(t.images[i].image, targetRead, resourceRenderTarget)
		syscall.SyscallN(method(d.list, 48), d.list, t.rtvs[i], uintptr(unsafe.Pointer(&clears[i])), 0, 0)
	}
	syscall.SyscallN(method(d.list, 46), d.list, uintptr(len(t.rtvs)), uintptr(unsafe.Pointer(&t.rtvs[0])), 0, uintptr(unsafe.Pointer(&d.depthDSV)))
	return nil
}

func (d *Device) finishAttachments(o *screenPass) {
	t := o.active
	o.active = nil
	d.bindWorld()
	for i := range t.images {
		d.transition(t.images[i].image, resourceRenderTarget, targetRead)
	}
}

func (d *Device) bindWorld() {
	if w := d.world.active; w != nil {
		syscall.SyscallN(method(d.list, 46), d.list, uintptr(len(w.rtvs)), uintptr(unsafe.Pointer(&w.rtvs[0])), 0, uintptr(unsafe.Pointer(&d.depthDSV)))
	} else {
		syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&d.colorRTV)), 0, uintptr(unsafe.Pointer(&d.depthDSV)))
	}
}

// ResolveOIT composites a run of weighted draws onto the active destination.
// Call this before switching views. DrawProgram and End resolve automatically.
func (d *Device) ResolveOIT() error {
	o := &d.oit
	t := o.active
	if t == nil {
		return nil
	}
	d.finishAttachments(o)
	if d.world.active != nil {
		d.reveal = &t.images[1]
	}
	t.samples[0], t.samples[1] = &t.images[0], &t.images[1]
	b := Bindings{Textures: map[uint32][]*Texture{0: t.samples[0:1], 1: t.samples[1:2]}}
	return d.DrawProgram(&o.resolve, &o.triangle, []byte{0, 0, 0, 0}, 4, b)
}

// Match opaque.renderpass: FP16 radiance, FP32 positions (the alpha channel
// carries bitwise surface flags), and FP16 normals with response.
var worldFormats = [3]uint32{10, 2, 10}

// SetViewportDisplay selects the editor compositor only for this view.
func (d *Device) SetViewportDisplay(enabled bool) { d.world.viewport = enabled }

// BeginWorld preserves the destination depth buffer across world and UI.
func (d *Device) BeginWorld() error {
	o := &d.world
	if !d.recording || o.active != nil || d.colorRTV == 0 {
		return errors.New("invalid D3D12 world pass")
	}
	if err := d.ResolveOIT(); err != nil {
		return err
	}
	if o.targets == nil {
		// combine.vert scales by two and inverts Y before the compiler's
		// Vulkan clip-space correction. UV zero is the top left pixel.
		white := [4]float32{1, 1, 1, 1}
		vertices := [3]Vertex{
			{Position: [3]float32{-0.5, 0.5, 0}, Color: white},
			{Position: [3]float32{1.5, 0.5, 0}, UV: [2]float32{2, 0}, Color: white},
			{Position: [3]float32{-0.5, -1.5, 0}, UV: [2]float32{0, 2}, Color: white},
		}
		inputs := []Input{{0, 6, 0, 0}, {1, 6, 0, 36}, {2, 2, 0, 48}, {3, 16, 0, 12}, {4, 2, 0, 20}, {5, 4, 0, 64}, {6, 2, 0, 80}, {7, 6, 0, 96}}
		for i := range uint32(5) {
			inputs = append(inputs, Input{8 + i, 2, 1, 16 * i})
		}
		if err := d.initScreenPass(o, "combine", vertices, inputs); err != nil {
			return err
		}
	}
	d.reveal, d.rigid, d.particleMotion = nil, nil, nil
	return d.beginAttachments(o, worldFormats[:], make([][4]float32, 3))
}

// DiscardView restores attachment states after a failed frame. In
// particular, a failed editor pass must not leave the next frame targeting
// a texture that is still marked as bound.
func (d *Device) DiscardView() {
	for _, pass := range []*screenPass{&d.oit, &d.distortion, &d.world} {
		if pass.active != nil {
			d.finishAttachments(pass)
		}
	}
	if d.activeDepth != nil {
		_ = d.EndTarget(d.activeColor, d.activeDepth)
	}
}

// EndWorld uses the stock display transform, including sky, atmospheric
// scattering, contact shadows, indirect lighting and selection outlines.
func (d *Device) EndWorld(globals []byte) error {
	return d.EndWorldCamera(globals, nil)
}

func (d *Device) EndWorldCamera(globals []byte, frame *CameraFrame) error {
	o := &d.world
	t := o.active
	if t == nil {
		return errors.New("no D3D12 world pass to resolve")
	}
	err := d.ResolveOIT()
	d.RasterSize(d.targetWidth, d.targetHeight)
	resolve := o.resolve
	t.samples = [4]*Texture{&t.images[0], &t.images[1], &t.images[2]}
	textures := t.samples[:3]
	if offset := d.distortion.active; offset != nil {
		d.finishAttachments(&d.distortion)
		resolve.PS = d.distortion.resolve.PS
		textures = append(textures, &offset.images[0])
	}
	if o.viewport {
		// LookupName inflates a new slice from the stock archive. Keep the
		// editor variant alongside each pass's regular compositor.
		pass, name := o, "viewport_combine.frag.spv"
		if len(textures) == 4 {
			pass, name = &d.distortion, "viewport_combine_distortion.frag.spv"
		}
		if pass.viewportPS == nil {
			pass.viewportPS = dxil.LookupName(name)
		}
		resolve.PS = pass.viewportPS
	}
	d.finishAttachments(o)
	if err != nil {
		return err
	}
	b := Bindings{Globals: globals, Textures: map[uint32][]*Texture{1: textures}, Buffers: map[uint32][]byte{9: nil}}
	if frame != nil {
		b.post, err = d.dispatchCamera(textures, globals, frame)
		if err != nil {
			return err
		}
		if frame.MarkPass != nil {
			frame.MarkPass("combine")
		}
	}
	// The alpha sentinel selects resolveCamera in combine.frag.
	instance := [20]float32{0: 1, 5: 1, 10: 1, 15: 1, 16: 1, 17: 1, 18: 1, 19: 2}
	const stride = uint32(unsafe.Sizeof(instance))
	return d.DrawProgram(&resolve, &o.triangle, unsafe.Slice((*byte)(unsafe.Pointer(&instance)), stride), stride, b)
}
