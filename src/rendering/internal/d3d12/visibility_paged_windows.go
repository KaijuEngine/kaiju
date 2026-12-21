//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"

	"kaijuengine.com/rendering/scene_visibility"
)

const pagedVisibilityModule = "scene_cells_ids.comp.spv"

// The immutable source holds the ordered boxes and all model matrices of
// one chunk. Material sections, LODs and shadow cascades share it. Only
// a header, an array of active leaf IDs and one uint per output instance
// are private to each visibility stream.
type placementSource struct {
	key                            *uint32
	leaves, header, count, records uint32
	buffer, address                uintptr
	charge                         uint64
	refs                           int
}

func (p *placementSource) release(d *Device) {
	p.refs--
	if p.refs == 0 {
		delete(d.placementSources, p.key)
		d.retire(p.buffer)
		d.visibilityMemory.retire(d, p.charge)
	}
}

func (d *Device) placements(words []uint32) (*placementSource, error) {
	key := &words[0]
	if p := d.placementSources[key]; p != nil {
		p.refs++
		return p, nil
	}
	// Validate all offsets into the raw source SRV once, before uploading.
	for i := range words[0] {
		cell := words[words[1]+10*i:]
		if cell[1] != min(32, words[6]-32*i) || cell[0] > words[7]-6*cell[1] ||
			cell[8] != 0 || cell[9] != 32*i {
			return nil, errors.New("invalid D3D12 placement leaf")
		}
	}
	n := len(words) * 4
	charge := uint64((n+65535)&^65535) * 2
	if !d.visibilityMemory.fits(d, charge) {
		return nil, ErrVisibilityBudget
	}
	buf, err := d.buffer(n, heapDefault, resourceCopyDest)
	if err != nil {
		return nil, err
	}
	staging, err := d.buffer(n, heapUpload, resourceGenericRead)
	if err != nil {
		release(buf)
		return nil, err
	}
	dst, err := mapBuffer(staging, n, false)
	if err != nil {
		release(staging)
		release(buf)
		return nil, err
	}
	copy(dst, unsafe.Slice((*byte)(unsafe.Pointer(key)), n))
	scalarCall(staging, 9, 0, 0)
	scalarCall(d.list, 15, buf, 0, staging, 0, uintptr(n))
	d.transition(buf, resourceCopyDest, computeRead)
	d.retire(staging)
	p := &placementSource{key: key, buffer: buf, address: scalarCall(buf, 11), charge: charge / 2, refs: 1,
		leaves: words[0], header: words[1], count: words[6], records: words[7]}
	if d.placementSources == nil {
		d.placementSources = make(map[*uint32]*placementSource)
	}
	d.placementSources[key] = p
	d.visibilityMemory.used += charge
	d.visibilityMemory.retire(d, charge/2)
	return p, nil
}

func (d *Device) NewPagedVisibility(src scene_visibility.CellBatch, capacity int) (*Visibility, error) {
	w := src.Words
	if !d.recording || len(src.Words) < 11 || src.DrawCount() != 1 || src.GroupsY != 1 || src.Words[0] == 0 ||
		src.Words[0] > 65535 || src.Words[9] != 16 || src.Words[10] != 0 || int(src.InstanceOffset(0)) != len(src.Words) ||
		w[3] != 41 || w[1] < 63 || w[7]%16 != 0 || uint64(w[1])+10*uint64(w[0]) > uint64(w[7]) ||
		uint64(w[7])+16*uint64(w[6]) != uint64(len(w)) || (uint64(w[6])+31)/32 != uint64(w[0]) ||
		w[7] < 6*w[6] || capacity < 1 || capacity > int(src.PlacementCount()) {
		return nil, errors.New("invalid D3D12 placement source")
	}
	if err := d.prepareIndirect(pagedVisibilityModule); err != nil {
		return nil, err
	}
	p, err := d.placements(src.Words)
	if err != nil {
		return nil, err
	}
	offset := ((src.Words[1] + src.Words[0] + 15) &^ 15) * 4
	size := uint64(offset) + uint64(capacity)*4
	charge := (size + 65535) &^ 65535
	if !d.visibilityMemory.fits(d, charge) {
		p.release(d)
		return nil, ErrVisibilityBudget
	}
	buffer, err := d.newResource(heapDefault, resourceDesc{dimension: 1, width: size, height: 1, depthOrArraySize: 1, mipLevels: 1, sampleCount: 1, layout: 1, flags: 4}, resourceCopyDest, 0)
	if err != nil {
		p.release(d)
		return nil, err
	}
	d.visibilityMemory.used += charge
	return &Visibility{owner: d, models: p, charge: charge, indirectDraw: indirectDraw{
		buffer: buffer, command: src.CommandOffset(0) * 4, instances: offset, size: uint32(capacity * 4),
	}}, nil
}

type visibilityBatch struct {
	barrierBatch
	jobs []visibilityJob
}

type visibilityJob struct {
	stream                         *Visibility
	upload, offset, bytes, control uintptr
	shadow                         bool
}

func (v *Visibility) validPages(b scene_visibility.CellBatch, mesh *Mesh, relist bool) bool {
	w, p := b.Words, v.models
	if p == nil || mesh == nil || b.GroupsY != 1 || b.GroupsX == 0 || b.GroupsX > p.leaves ||
		len(w) < int(p.header+b.GroupsX) || w[0] != b.GroupsX || w[1] != p.header || w[2] != p.header ||
		w[3] != v.command/4 || w[4] != 1 || w[5] != p.header || w[6] > v.size/4 ||
		w[7] != p.records || w[8] != v.instances/4 || w[9] != 16 || w[10] != 0 {
		return false
	}
	cmd := w[w[3]:]
	if cmd[0] == 0 || cmd[1] != 0 || cmd[2] > mesh.indexCount || cmd[0] > mesh.indexCount-cmd[2] || cmd[3] != 0 || cmd[4] != 0 {
		return false
	}
	if !relist {
		return v.leaves == w[0] && v.candidates == w[6]
	}
	// The kernel assumes sorted whole leaves. Capacity is in placements,
	// and the last leaf may be short, so group count alone isn't sufficient.
	var next uint32
	for _, leaf := range w[p.header : p.header+b.GroupsX] {
		if leaf < next || leaf >= p.leaves {
			return false
		}
		next = leaf + 1
	}
	n := 32 * b.GroupsX
	if next == p.leaves {
		n -= p.leaves*32 - p.count
	}
	return n == w[6]
}

// QueuePaged snapshots the changing part of a visibility stream. Flush all
// independent streams in the pass before drawing or releasing any of them.
func (d *Device) QueuePaged(v *Visibility, b scene_visibility.CellBatch, mesh *Mesh, shadow, relist bool) error {
	if !d.recording || v == nil || v.owner != d || v.queued || !v.validPages(b, mesh, relist || !v.ready) {
		return errors.New("invalid D3D12 paged visibility dispatch")
	}
	if !shadow {
		if err := v.feedback(d); err != nil {
			return err
		}
	}
	n := b.Words[1]
	if !v.ready || relist {
		n += b.GroupsX
	}
	page, off, err := d.stageRange(unsafe.Slice((*byte)(unsafe.Pointer(&b.Words[0])), 4*n))
	if err != nil {
		return err
	}
	groups := [3]uint32{b.GroupsX, 1, 1}
	cb, err := d.stage(unsafe.Slice((*byte)(unsafe.Pointer(&groups)), unsafe.Sizeof(groups)))
	if err != nil {
		return err
	}
	d.paged.jobs = append(d.paged.jobs, visibilityJob{v, page.resource, uintptr(off), uintptr(n) * 4, cb, shadow})
	v.queued, v.leaves, v.candidates = true, b.GroupsX, b.PlacementCount()
	return nil
}

func (d *Device) FlushPaged() {
	b := &d.paged
	if len(b.jobs) == 0 {
		return
	}
	for _, j := range b.jobs {
		if j.stream.ready {
			b.transition(j.stream.buffer, visibilityRead, resourceCopyDest)
		}
	}
	b.apply(d.list)
	for _, j := range b.jobs {
		scalarCall(d.list, 15, j.stream.buffer, 0, j.upload, j.offset, j.bytes)
		b.transition(j.stream.buffer, resourceCopyDest, uavState)
	}
	b.apply(d.list)
	p := d.graphics.indirect.states[pagedVisibilityModule]
	d.graphics.unbind()
	scalarCall(d.list, 25, p.state)
	scalarCall(d.list, 29, p.signature)
	var source uintptr
	for _, j := range b.jobs {
		v := j.stream
		scalarCall(d.list, 41, 0, scalarCall(v.buffer, 11))
		scalarCall(d.list, 37, 1, j.control)
		if source != v.models.address {
			source = v.models.address
			scalarCall(d.list, 39, 2, source)
			scalarCall(d.list, 39, 3, source)
		}
		scalarCall(d.list, 14, uintptr(v.leaves), 1, 1)
		b.transition(v.buffer, uavState, visibilityRead)
	}
	b.apply(d.list)
	slot := d.FrameSlot()
	for _, j := range b.jobs {
		v := j.stream
		if !j.shadow {
			scalarCall(d.list, 15, v.page.buffer, uintptr(v.offset+slot)*4, v.buffer, uintptr(v.command)+4, 4)
			v.pending[slot] = d.serial + 1
		}
		v.ready, v.queued = true, false
	}
	clear(b.jobs)
	b.jobs = b.jobs[:0]
}

// DrawPaged uses only the four-byte model reference as an advancing
// instance stream. Slot two supplies a shared, zero-stride material tail.
func (d *Device) DrawPaged(v *Visibility, program *Program, mesh *Mesh, bindings Bindings, tail []byte) error {
	if !d.recording || v == nil || v.owner != d || v.models == nil || !v.ready || v.queued || program == nil || len(tail) == 0 {
		return errors.New("invalid D3D12 paged draw")
	}
	if !program.DepthOnly {
		if err := v.feedback(d); err != nil {
			return err
		}
	}
	bindings.placementSource = v.models.address
	bindings.staticTail = tail
	return d.drawProgram(program, mesh, nil, 4, bindings, &v.indirectDraw)
}

func (d *Device) bindPlacements(layout []binding, b Bindings) error {
	root := uintptr(2)
	if len(layout) > 0 {
		root++
		for _, item := range layout {
			if item.dimension != viewBuffer {
				root++
				break
			}
		}
	}
	scalarCall(d.list, 40, root, b.placementSource)
	scalarCall(d.list, 40, root+1, b.placementSource)
	address, err := d.stage(b.staticTail)
	if err != nil {
		return err
	}
	vb := struct {
		address      uintptr
		size, stride uint32
	}{address: address, size: uint32(len(b.staticTail))}
	syscall.SyscallN(method(d.list, 44), d.list, 2, 1, uintptr(unsafe.Pointer(&vb)))
	return nil
}
