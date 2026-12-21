//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/dxil"
)

type SkyField struct {
	owner *Device
	data  cameraBuffer
	solve pipeline
}

func (s *SkyField) Close() {
	s.owner.retire(s.data.resource)
	s.owner.retirePipeline(s.solve)
	*s = SkyField{}
}

func (d *Device) NewSkyField(size int, baked bool) (*SkyField, error) {
	s := &SkyField{owner: d}
	if err := d.cameraStorage(&s.data, size); err != nil {
		return nil, err
	}
	if baked {
		return s, nil
	}
	code := dxil.LookupName("sky_visibility.comp.spv")
	if len(code) == 0 {
		s.Close()
		return nil, errors.New("missing D3D12 skylight kernel")
	}
	root, err := d.createSignature(rootDescription{count: 1, params: &rootParameter{kind: 4}})
	if err != nil {
		s.Close()
		return nil, err
	}
	s.solve.signature = root
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	hr := call(d.device, 11, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&s.solve.state)))
	if err := check(hr, "D3D12 sky visibility"); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Dynamic fields keep the previous probes resident. Only replace the dispatch
// header and density data, then recompute probes in the changed receiver prism.
func (d *Device) UpdateSky(s *SkyField, src []byte, groups int) error {
	if !d.recording || s == nil || s.data.resource == 0 || len(src) != int(s.data.bytes) || len(src) <= 64 || (groups > 0) != (s.solve.state != 0) {
		return errors.New("invalid D3D12 skylight update")
	}
	input := src
	if groups > 0 {
		input = src[(len(src)-64)/2:]
	}
	page, offset, err := d.stageRange(input)
	if err != nil {
		return err
	}
	if groups > 0 {
		copy(page.mapped[offset:offset+64], src[:64])
	}
	r := s.data.resource
	d.transition(r, targetRead, resourceCopyDest)
	if groups > 0 {
		scalarCall(d.list, 15, r, 0, page.resource, uintptr(offset), 64)
		scalarCall(d.list, 15, r, uintptr(len(src)-len(input)+64), page.resource, uintptr(offset+64), uintptr(len(input)-64))
		d.transition(r, resourceCopyDest, uavState)
		d.graphics.unbind()
		scalarCall(d.list, 25, s.solve.state)
		scalarCall(d.list, 29, s.solve.signature)
		scalarCall(d.list, 41, 0, scalarCall(r, 11))
		scalarCall(d.list, 14, uintptr(groups), 2, 1)
		d.transition(r, uavState, targetRead)
	} else {
		scalarCall(d.list, 15, r, 0, page.resource, uintptr(offset), uintptr(len(src)))
		d.transition(r, resourceCopyDest, targetRead)
	}
	return nil
}
