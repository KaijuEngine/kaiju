//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/scene_visibility"
)

const visibilityModule = "scene_cells.comp.spv"

// Visibility keeps one single-prototype batch resident on the GPU.
// Subsequent dispatches upload just the camera, command and material tail.
type Visibility struct {
	owner *Device
	indirectDraw
	ready bool
}

func (v *Visibility) Close() {
	v.owner.retire(v.buffer)
	*v = Visibility{}
}

func (d *Device) NewVisibility(b scene_visibility.CellBatch) (*Visibility, error) {
	if len(b.Words) < 11 || b.DrawCount() != 1 || b.GroupsY != 1 || b.GroupsX == 0 || b.GroupsX > 65535 ||
		b.InstanceOffset(1) > 1<<27 || b.InstanceOffset(1) <= b.InstanceOffset(0) ||
		uint32(len(b.Words)) < b.InstanceOffset(0) || b.CommandOffset(0)+5 > b.Words[1] {
		return nil, errors.New("invalid D3D12 visibility batch")
	}
	if err := d.prepareIndirect(visibilityModule); err != nil {
		return nil, err
	}
	buf, err := d.newResource(heapDefault, resourceDesc{
		dimension: 1, width: uint64(b.InstanceOffset(1)) * 4, height: 1, depthOrArraySize: 1, mipLevels: 1, sampleCount: 1, layout: 1, flags: 4,
	}, resourceCopyDest, 0)
	if err != nil {
		return nil, err
	}
	return &Visibility{owner: d, indirectDraw: indirectDraw{
		buffer: buf, command: b.CommandOffset(0) * 4, instances: b.InstanceOffset(0) * 4, size: (b.InstanceOffset(1) - b.InstanceOffset(0)) * 4,
	}}, nil
}

func (d *Device) DrawVisible(v *Visibility, b scene_visibility.CellBatch, program *Program, mesh *Mesh, bindings Bindings, refresh bool) error {
	if !d.recording || v == nil || v.buffer == 0 || mesh == nil || mesh.indexCount == 0 {
		return errors.New("invalid D3D12 static draw")
	}
	if !v.ready || refresh {
		words := b.Words[1]
		if !v.ready {
			words = b.InstanceOffset(0)
		}
		if words > uint32(len(b.Words)) || words*4 > v.instances {
			return errors.New("invalid visibility upload size")
		}
		src := unsafe.Slice((*byte)(unsafe.Pointer(&b.Words[0])), words*4)
		page, off, err := d.stageRange(src)
		if err != nil {
			return err
		}
		groups := [3]uint32{b.GroupsX, 1, 1}
		cb, err := d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&groups)), unsafe.Sizeof(groups)))
		if err != nil {
			return err
		}
		if v.ready {
			d.transition(v.buffer, indirectRead, resourceCopyDest)
		}
		scalarCall(d.list, 15, v.buffer, 0, page.resource, uintptr(off), uintptr(len(src)))
		d.transition(v.buffer, resourceCopyDest, uavState)
		p := d.graphics.indirect.states[visibilityModule]
		d.graphics.unbind()
		scalarCall(d.list, 25, p.state)
		scalarCall(d.list, 29, p.signature)
		scalarCall(d.list, 41, 0, scalarCall(v.buffer, 11))
		scalarCall(d.list, 37, 1, cb)
		scalarCall(d.list, 14, uintptr(b.GroupsX), 1, 1)
		d.transition(v.buffer, uavState, indirectRead)
		v.ready = true
	}
	return d.drawProgram(program, mesh, nil, b.Words[9]*4, bindings, &v.indirectDraw)
}
