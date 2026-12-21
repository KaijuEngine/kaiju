//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

// GenerateMips runs between frames, after initial upload or a batch of
// patches. Each source view exposes just the preceding level so that the
// render target is never simultaneously bound for sampling.
func (d *Device) GenerateMips(t *Texture) error {
	if d.recording || t == nil || t.image == 0 || t.depthSRV {
		return errors.New("invalid D3D12 mipmap target")
	}
	if t.levels <= 1 {
		return nil
	}
	m := &d.mipmap
	if m.triangle.buffer == 0 {
		v := [3]Vertex{{Position: [3]float32{-1, -1, 0}}, {Position: [3]float32{3, -1, 0}}, {Position: [3]float32{-1, 3, 0}}}
		if err := d.initScreenPass(m, "composite", v, []Input{{Format: 6}}); err != nil {
			return err
		}
		m.resolve.PS = dxil.LookupName("mipmap.frag.spv")
		m.resolve.Blend = false
	}
	// OMSetRenderTargets consumes CPU-only RTV descriptors at record
	// time. One descriptor can serve each successive mip and texture.
	if d.mipRTV == 0 {
		views, err := d.descriptorHeap(2, 1, 0)
		if err != nil {
			return err
		}
		d.mipRTV = views
	}
	if err := d.prepareFrame(); err != nil {
		return err
	}
	d.recording = true
	defer func() { d.recording = false }()
	p := m.resolve
	p.mipFormat = t.format
	src := *t
	src.levels, src.grayView = 1, false
	w, h := t.width, t.height
	rtv := cpuStart(d.mipRTV)
	for level := uint32(1); level < t.levels; level++ {
		w, h = max(1, w/2), max(1, h/2)
		src.firstMip = level - 1
		view := [6]uint32{t.format, 4, level} // D3D12_RTV_DIMENSION_TEXTURE2D
		syscall.SyscallN(method(d.device, 20), d.device, t.image, uintptr(unsafe.Pointer(&view)), rtv)
		d.transitionLevel(t.image, level, targetRead, resourceRenderTarget)
		syscall.SyscallN(method(d.list, 46), d.list, 1, uintptr(unsafe.Pointer(&rtv)), 0, 0)
		d.RasterSize(w, h)
		inverse := [2]float32{1 / float32(w), 1 / float32(h)}
		bind := Bindings{Push: unsafe.Slice((*byte)(unsafe.Pointer(&inverse)), 8), Textures: map[uint32][]*Texture{0: {&src}}}
		err := d.DrawProgram(&p, &m.triangle, []byte{0, 0, 0, 0}, 4, bind)
		scalarCall(d.list, 46, 0, 0, 0, 0)
		d.transitionLevel(t.image, level, resourceRenderTarget, targetRead)
		if err != nil {
			return err
		}
	}
	return nil
}
