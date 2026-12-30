//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"unsafe"
)

// RunRayQueries builds a static triangle BLAS and an identity TLAS. The
// caller writes one count followed by eight words per ray (xyz, limit,
// direction, pad). Each dispatch synchronously replaces the first four
// words of every ray with its primitive ID, t, u, v. The callback owns
// the work slice and dispatch function only for the duration of the call.
func RunRayQueries(code []byte, vertices []float32, maxRays int, run func(string, []uint32, func(uint32) error) error) error {
	if len(code) == 0 || len(vertices) == 0 || len(vertices)%9 != 0 || len(vertices)/9 > 1<<29 || maxRays <= 0 || maxRays > 65535*64 || run == nil {
		return errors.New("invalid offscreen DXR inputs")
	}
	d := new(Device)
	defer d.Close()
	if err := d.initializeDesktop(0, 0, 0, false); err != nil {
		return err
	}
	if err := d.EnableDXR(); err != nil {
		return err
	}
	var blas, tlas Acceleration
	defer blas.Close()
	defer tlas.Close()
	if err := d.buildOffscreenScene(vertices, &blas, &tlas); err != nil {
		return err
	}
	d.FreeRayScratch()

	// Root descriptors: t0 = acceleration structure, t1 = ray buffer,
	// u0 = packed hit readback. No descriptor heap or framebuffer.
	params := [...]rootParameter{{kind: 3}, {kind: 3, count: 1}, {kind: 4}}
	root, err := d.createSignature(rootDescription{count: uint32(len(params)), params: &params[0]})
	if err != nil {
		return err
	}
	defer release(root)
	desc := computePipelineDesc{root: root, cs: shaderBytecode{&code[0], uintptr(len(code))}}
	var state uintptr
	if err := check(call(d.device, 11, uintptr(unsafe.Pointer(&desc)), uintptr(unsafe.Pointer(iidPipelineState)), uintptr(unsafe.Pointer(&state))), "DXR query compute pipeline"); err != nil {
		return err
	}
	defer release(state)
	work := make([]uint32, 1+8*maxRays)
	input, err := d.buffer(len(work)*4, heapUpload, resourceGenericRead)
	if err != nil {
		return err
	}
	defer release(input)
	src, err := mapBuffer(input, len(work)*4, false)
	if err != nil {
		return err
	}
	defer scalarCall(input, 9, 0, 0)
	var output dxrBuffer
	if err := output.ensure(d, uint64(maxRays)*16, uavState); err != nil {
		return err
	}
	defer release(output.resource)
	readback, err := d.buffer(maxRays*16, heapReadback, resourceCopyDest)
	if err != nil {
		return err
	}
	defer release(readback)
	dst, err := mapBuffer(readback, maxRays*16, true)
	if err != nil {
		return err
	}
	defer scalarCall(readback, 9, 0, 0)
	hits := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[0])), maxRays*4)
	return run(d.AdapterName()+" ("+d.adapterID.String()+", DXR)", work, func(groups uint32) error {
		n := int(work[0])
		if n < 1 || n > maxRays || groups != uint32((n+63)/64) {
			return errors.New("invalid offscreen DXR batch")
		}
		copy(src, unsafe.Slice((*byte)(unsafe.Pointer(&work[0])), (1+n*8)*4))
		if err := d.reset(); err != nil {
			return err
		}
		scalarCall(d.list, 25, state)
		scalarCall(d.list, 29, root)
		scalarCall(d.list, 39, 0, tlas.Address())
		scalarCall(d.list, 39, 1, scalarCall(input, 11))
		scalarCall(d.list, 41, 2, output.address)
		scalarCall(d.list, 14, uintptr(groups), 1, 1)
		d.transition(output.resource, uavState, resourceCopySource)
		scalarCall(d.list, 15, readback, 0, output.resource, 0, uintptr(n*16))
		d.transition(output.resource, resourceCopySource, uavState)
		if err := d.submit(); err != nil {
			return err
		}
		for i := range n {
			copy(work[1+i*8:5+i*8], hits[i*4:4+i*4])
		}
		return nil
	})
}

func (d *Device) buildOffscreenScene(vertices []float32, blas, tlas *Acceleration) error {
	upload, err := d.upload(len(vertices)*4, func(data []byte) {
		copy(data, unsafe.Slice((*byte)(unsafe.Pointer(&vertices[0])), len(vertices)*4))
	})
	if err != nil {
		return err
	}
	defer release(upload)
	if err := d.prepareFrame(); err != nil {
		return err
	}
	// Vertex-only input; avoid inflating static triangles to runtime Vertex.
	g := &d.dxr.geometry
	*g = dxrTriangles{flags: dxrOpaque, vertexFormat: 6, vertexCount: uint32(len(vertices) / 3), vertices: scalarCall(upload, 11), stride: 12}
	inputs := dxrInputs{kind: dxrBottomLevel, flags: dxrPreferFastTrace, count: 1, data: uintptr(unsafe.Pointer(g))}
	if err := d.buildDXR(blas, dxrLayout{count: g.vertexCount, flags: inputs.flags}, inputs); err != nil {
		d.preparing = false
		return err
	}
	inst := [16]uint32{0: 0x3f800000, 5: 0x3f800000, 10: 0x3f800000, 12: 0xff000000, 14: uint32(blas.Address()), 15: uint32(blas.Address() >> 32)}
	d.preparing = false
	d.recording = true
	err = d.BuildTLAS(tlas, unsafe.Slice((*byte)(unsafe.Pointer(&inst[0])), 64))
	d.recording = false
	if err != nil {
		return err
	}
	return d.submit()
}
