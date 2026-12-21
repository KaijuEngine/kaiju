//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/scene_visibility"
)

const visibilityModule = "scene_cells.comp.spv"

// The command buffer remains readable both by ExecuteIndirect and by
// CopyBufferRegion, so collecting the count needs no extra transition.
const visibilityRead = indirectRead | resourceCopySource

// ErrVisibilityBudget selects CPU culling before overcommitting the adapter.
var ErrVisibilityBudget = errors.New("D3D12 static visibility budget exhausted")

// Keep both the resident allocation and its initial upload charged until
// retirement. The upload fits within the resident buffer and is released
// after first use, so this is a conservative upper bound.
type visibilityBudget struct {
	used    uint64
	retired [2]struct {
		bytes  uint64
		serial uintptr
	}
}

func (m *visibilityBudget) fits(d *Device, charge uint64) bool {
	for i := range m.retired {
		r := &m.retired[i]
		if r.bytes != 0 && r.serial <= d.serial && r.serial != d.slots[i].serial {
			m.used -= r.bytes
			r.bytes = 0
		}
	}
	limit := uint64(3 << 30)
	if d.videoMemory != 0 {
		limit = min(limit, 3*(d.videoMemory/16))
	}
	return m.used+charge <= limit
}

func (m *visibilityBudget) retire(d *Device, charge uint64) {
	i := d.current
	serial := d.serial + 1
	if !d.recording && !d.preparing {
		if d.slots[i].serial == 0 {
			i = 1 - i
		}
		serial = d.slots[i].serial
		if serial == 0 {
			m.used -= charge
			return
		}
	}
	m.retired[i].serial = serial
	m.retired[i].bytes += charge
}

// Camera draws share a persistently mapped readback page. Each stream
// owns one word per in-flight slot until it is closed. The device only
// keeps a non-owning pointer to the page currently accepting streams.
type visibilityPage struct {
	buffer     uintptr
	words      []uint32
	used, refs int
}

// Visibility keeps one single-prototype batch resident on the GPU.
// Subsequent dispatches upload just the camera, command and material tail.
type Visibility struct {
	owner *Device
	indirectDraw
	ready              bool
	page               *visibilityPage
	offset             int
	pending            [2]uintptr
	published          uintptr
	visible            uint32
	charge             uint64
	source             []uint32
	models             *placementSource
	queued             bool
	leaves, candidates uint32
}

func (v *Visibility) Close() {
	if v.models != nil {
		v.models.release(v.owner)
	}
	if p := v.page; p != nil {
		p.refs--
		if p.refs == 0 {
			if v.owner.visibility == p {
				v.owner.visibility = nil
			}
			scalarCall(p.buffer, 9, 0, 0)
			v.owner.retire(p.buffer)
		}
	}
	if v.owner != nil {
		v.owner.visibilityMemory.retire(v.owner, v.charge)
	}
	v.owner.retire(v.buffer)
	*v = Visibility{}
}

func (v *Visibility) feedback(d *Device) error {
	if v.page == nil {
		p := d.visibility
		if p == nil || p.used+len(v.pending) > len(p.words) {
			const size = 64 << 10
			buffer, err := d.buffer(size, heapReadback, resourceCopyDest)
			if err != nil {
				return err
			}
			mapped, err := mapBuffer(buffer, size, true)
			if err != nil {
				release(buffer)
				return err
			}
			p = &visibilityPage{buffer: buffer, words: unsafe.Slice((*uint32)(unsafe.Pointer(&mapped[0])), size/4)}
			d.visibility = p
		}
		v.page, v.offset = p, p.used
		p.used += len(v.pending)
		p.refs++
	}
	// Reclaiming a slot clears its serial after waiting for the fence.
	// A newer serial also proves completion if this stream skipped frames.
	for slot, serial := range v.pending {
		if serial > v.published && serial <= d.serial && d.slots[slot].serial != serial {
			v.visible = v.page.words[v.offset+slot]
			v.published = serial
		}
	}
	return nil
}

// Visible returns the last completed camera count, including on frames
// which reuse the previously generated indirect draw without a dispatch.
func (v *Visibility) Visible() int { return int(v.visible) }

func (d *Device) NewVisibility(b scene_visibility.CellBatch) (*Visibility, error) {
	return d.NewVisibilitySource(b, nil)
}

// NewVisibilitySource accepts a separately packed immutable payload, avoiding
// a second copy in Go for each section and cascade of an ordered field.
func (d *Device) NewVisibilitySource(b scene_visibility.CellBatch, source []uint32) (*Visibility, error) {
	if len(b.Words) < 11 || b.DrawCount() != 1 || b.GroupsY != 1 || b.GroupsX == 0 || b.GroupsX > 65535 ||
		b.InstanceOffset(1) > 1<<27 || b.InstanceOffset(1) <= b.InstanceOffset(0) ||
		uint32(len(b.Words)+len(source)) < b.InstanceOffset(0) || b.CommandOffset(0)+5 > b.Words[1] {
		return nil, errors.New("invalid D3D12 visibility batch")
	}
	charge := 2 * ((uint64(b.InstanceOffset(1))*4 + 65535) &^ 65535)
	if !d.visibilityMemory.fits(d, charge) {
		return nil, ErrVisibilityBudget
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
	d.visibilityMemory.used += charge
	return &Visibility{owner: d, charge: charge, source: source, indirectDraw: indirectDraw{
		buffer: buf, command: b.CommandOffset(0) * 4, instances: b.InstanceOffset(0) * 4, size: (b.InstanceOffset(1) - b.InstanceOffset(0)) * 4,
	}}, nil
}

func (v *Visibility) upload(d *Device, b scene_visibility.CellBatch) (uintptr, uintptr, uintptr, error) {
	words := b.Words[1]
	if !v.ready {
		words = b.InstanceOffset(0)
	}
	if words > uint32(len(b.Words)+len(v.source)) || words*4 > v.instances {
		return 0, 0, 0, errors.New("invalid visibility upload size")
	}
	n := int(words) * 4
	header := unsafe.Slice((*byte)(unsafe.Pointer(&b.Words[0])), min(len(b.Words)*4, n))
	if !v.ready && (n > 65536 || len(v.source) != 0) {
		// A one-off immutable upload must not grow the reusable frame
		// arena to the peak size of every static field in a scene.
		r, err := d.buffer(n, heapUpload, resourceGenericRead)
		if err != nil {
			return 0, 0, 0, err
		}
		dst, err := mapBuffer(r, n, false)
		if err != nil {
			release(r)
			return 0, 0, 0, err
		}
		copy(dst, header)
		if n > len(header) {
			copy(dst[len(header):], unsafe.Slice((*byte)(unsafe.Pointer(&v.source[0])), n-len(header)))
		}
		scalarCall(r, 9, 0, 0)
		d.retire(r)
		return r, 0, uintptr(n), nil
	}
	page, off, err := d.stageRange(header)
	if err != nil {
		return 0, 0, 0, err
	}
	return page.resource, uintptr(off), uintptr(n), nil
}

func (d *Device) DrawVisible(v *Visibility, b scene_visibility.CellBatch, program *Program, mesh *Mesh, bindings Bindings, refresh bool) error {
	if !d.recording || v == nil || v.owner != d || v.buffer == 0 || mesh == nil || mesh.indexCount == 0 || program == nil {
		return errors.New("invalid D3D12 static draw")
	}
	if !program.DepthOnly {
		if err := v.feedback(d); err != nil {
			return err
		}
	}
	if !v.ready || refresh {
		upload, off, size, err := v.upload(d, b)
		if err != nil {
			return err
		}
		groups := [3]uint32{b.GroupsX, 1, 1}
		cb, err := d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&groups)), unsafe.Sizeof(groups)))
		if err != nil {
			return err
		}
		if v.ready {
			d.transition(v.buffer, visibilityRead, resourceCopyDest)
		}
		scalarCall(d.list, 15, v.buffer, 0, upload, off, size)
		v.source = nil
		d.transition(v.buffer, resourceCopyDest, uavState)
		p := d.graphics.indirect.states[visibilityModule]
		d.graphics.unbind()
		scalarCall(d.list, 25, p.state)
		scalarCall(d.list, 29, p.signature)
		scalarCall(d.list, 41, 0, scalarCall(v.buffer, 11))
		scalarCall(d.list, 37, 1, cb)
		scalarCall(d.list, 14, uintptr(b.GroupsX), 1, 1)
		d.transition(v.buffer, uavState, visibilityRead)
		if !program.DepthOnly {
			slot := d.FrameSlot()
			scalarCall(d.list, 15, v.page.buffer, uintptr(v.offset+slot)*4, v.buffer, uintptr(v.command)+4, 4)
			v.pending[slot] = d.serial + 1
		}
		v.ready = true
	}
	return d.drawProgram(program, mesh, nil, b.Words[9]*4, bindings, &v.indirectDraw)
}
