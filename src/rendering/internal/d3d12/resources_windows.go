//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"unsafe"
)

const (
	formatRGBA8UNorm = 28
	formatR32Uint    = 42
	heapDefault      = 1
	heapUpload       = 2
	heapReadback     = 3

	resourceRenderTarget = 0x4
	resourcePixelShader  = 0x80
	resourceCopyDest     = 0x400
	resourceCopySource   = 0x800
	resourceGenericRead  = 0xac3
)

// The native structs below use the x64 layouts in d3d12.h.
type resourceDesc struct {
	dimension                                         uint32
	alignment, width                                  uint64
	height                                            uint32
	depthOrArraySize, mipLevels                       uint16
	format, sampleCount, sampleQuality, layout, flags uint32
}

type heapProperties struct {
	kind, cpuPage, memoryPool, creationMask, visibleMask uint32
}

//go:uintptrescapes
func (d *Device) newResource(heap uint32, desc resourceDesc, initial uint32, clear uintptr) (uintptr, error) {
	props := heapProperties{kind: heap, creationMask: 1, visibleMask: 1}
	var obj uintptr
	err := check(call(d.device, 27, uintptr(unsafe.Pointer(&props)), 0,
		uintptr(unsafe.Pointer(&desc)), uintptr(initial), clear, uintptr(unsafe.Pointer(iidResource)),
		uintptr(unsafe.Pointer(&obj))), "CreateCommittedResource")
	return obj, err
}

func (d *Device) buffer(size int, heap, state uint32) (uintptr, error) {
	return d.newResource(heap, resourceDesc{
		dimension: 1, width: uint64(size), height: 1, depthOrArraySize: 1,
		mipLevels: 1, sampleCount: 1, layout: 1, // ROW_MAJOR
	}, state, 0)
}

// Only the returned native memory is mapped. No Go pointer survives the call.
func mapBuffer(buffer uintptr, size int, read bool) ([]byte, error) {
	var data unsafe.Pointer
	var readRange [2]uintptr
	if read {
		readRange[1] = uintptr(size)
	}
	if err := check(call(buffer, 8, 0, uintptr(unsafe.Pointer(&readRange)), uintptr(unsafe.Pointer(&data))), "Map"); err != nil {
		return nil, err
	}
	return unsafe.Slice((*byte)(data), size), nil
}

func (d *Device) upload(size int, write func([]byte)) (uintptr, error) {
	if d.device == 0 || d.recording {
		return 0, errors.New("d3d12: uploads require a live device between frames")
	}
	staging, err := d.buffer(size, heapUpload, resourceGenericRead)
	if err != nil {
		return 0, err
	}
	data, err := mapBuffer(staging, size, false)
	if err != nil {
		release(staging)
		return 0, err
	}
	write(data)
	call(staging, 9, 0, 0) // Unmap, whole buffer written.
	return staging, nil
}

type Mesh struct {
	buffer                  uintptr
	vertexCount, indexCount uint32
}

// Vertices and optional 32-bit indices share a single immutable allocation.
func (d *Device) NewMesh(vertices []Vertex, indices []uint32) (*Mesh, error) {
	vb, ib := len(vertices)*int(unsafe.Sizeof(Vertex{})), len(indices)*4
	if vb == 0 || vb > math.MaxUint32 || ib > math.MaxUint32 {
		return nil, errors.New("invalid D3D12 mesh buffer size")
	}
	for _, i := range indices {
		if int(i) >= len(vertices) {
			return nil, errors.New("D3D12 mesh index out of bounds")
		}
	}
	staging, err := d.upload(vb+ib, func(data []byte) {
		copy(data, unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(vertices))), vb))
		copy(data[vb:], unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(indices))), ib))
	})
	if err != nil {
		return nil, err
	}
	defer release(staging)
	gpu, err := d.buffer(vb+ib, heapDefault, resourceCopyDest)
	if err != nil {
		return nil, err
	}
	if err = d.reset(); err == nil {
		call(d.list, 15, gpu, 0, staging, 0, uintptr(vb+ib)) // CopyBufferRegion
		d.transition(gpu, resourceCopyDest, 0x1|0x2)         // VERTEX_AND_CONSTANT_BUFFER | INDEX_BUFFER
		err = d.submit()
	}
	if err != nil {
		release(gpu)
		return nil, err
	}
	return &Mesh{buffer: gpu, vertexCount: uint32(len(vertices)), indexCount: uint32(len(indices))}, nil
}

func (m *Mesh) bind(list uintptr) uint32 {
	// D3D12_VERTEX_BUFFER_VIEW and D3D12_INDEX_BUFFER_VIEW share this layout.
	type view struct {
		address               uintptr
		bytes, strideOrFormat uint32
	}
	const stride = uint32(unsafe.Sizeof(Vertex{}))
	v := view{call(m.buffer, 11), m.vertexCount * stride, stride} // GetGPUVirtualAddress
	call(list, 44, 0, 1, uintptr(unsafe.Pointer(&v)))             // IASetVertexBuffers
	if m.indexCount != 0 {
		i := view{v.address + uintptr(v.bytes), m.indexCount * 4, formatR32Uint}
		call(list, 43, uintptr(unsafe.Pointer(&i))) // IASetIndexBuffer
	}
	return m.indexCount
}

func (m *Mesh) Close() {
	if m != nil {
		release(m.buffer)
		*m = Mesh{}
	}
}

// D3D12_TEXTURE_COPY_LOCATION. A zero kind selects subresource 0. A placed
// footprint describes one level of an RGBA8 image at buffer offset zero.
type copyLocation struct {
	resource                               uintptr
	kind                                   uint32
	offset                                 uint64
	format, width, height, depth, rowPitch uint32
}

func rgbaPitch(width int) int { return (4*width + 255) &^ 255 }

func placed(buffer uintptr, w, h int) copyLocation {
	return copyLocation{resource: buffer, kind: 1, format: formatRGBA8UNorm, width: uint32(w),
		height: uint32(h), depth: 1, rowPitch: uint32(rgbaPitch(w))}
}

func (d *Device) copyTexture(dst, src copyLocation) {
	call(d.list, 16, uintptr(unsafe.Pointer(&dst)), 0, 0, 0, uintptr(unsafe.Pointer(&src)), 0) // CopyTextureRegion
}

type Texture struct {
	image, heap uintptr
	linear      bool
}

// NewTexture uploads one tightly packed RGBA8 level before frame recording.
func (d *Device) NewTexture(pixels []byte, w, h int, linear bool) (*Texture, error) {
	if !validSize(w, h) || len(pixels) != w*h*4 {
		return nil, errors.New("invalid D3D12 RGBA8 texture dimensions or data length")
	}
	pitch := rgbaPitch(w)
	staging, err := d.upload(pitch*h, func(dst []byte) {
		for y := range h {
			copy(dst[y*pitch:], pixels[y*w*4:(y+1)*w*4])
		}
	})
	if err != nil {
		return nil, err
	}
	defer release(staging)
	image, err := d.newResource(heapDefault, resourceDesc{
		dimension: 3, width: uint64(w), height: uint32(h), depthOrArraySize: 1, mipLevels: 1,
		format: formatRGBA8UNorm, sampleCount: 1,
	}, resourceCopyDest, 0)
	if err != nil {
		return nil, err
	}
	if err = d.reset(); err == nil {
		d.copyTexture(copyLocation{resource: image}, placed(staging, w, h))
		d.transition(image, resourceCopyDest, resourcePixelShader)
		err = d.submit()
	}
	if err != nil {
		release(image)
		return nil, err
	}
	heap, err := d.descriptorHeap(0, 1, 1) // One shader-visible SRV.
	if err != nil {
		release(image)
		return nil, err
	}
	call(d.device, 18, image, 0, cpuStart(heap)) // CreateShaderResourceView, default view
	return &Texture{image: image, heap: heap, linear: linear}, nil
}

func (t *Texture) bind(list uintptr, rootIndex uint32) {
	call(list, 28, 1, uintptr(unsafe.Pointer(&t.heap)))  // SetDescriptorHeaps
	call(list, 32, uintptr(rootIndex), gpuStart(t.heap)) // SetGraphicsRootDescriptorTable
}

func (t *Texture) Close() {
	if t != nil {
		release(t.heap)
		release(t.image)
		*t = Texture{}
	}
}

type resources struct {
	readback uintptr
}

func (d *Device) destroyResources() {
	release(d.readback)
	d.readback = 0
}

// Present hands the image back to DXGI. Save the completed frame while
// it is still owned by the renderer, using one allocation per window size.
func (d *Device) copyFrame(backBuffer uintptr) error {
	if d.readback == 0 {
		var err error
		d.readback, err = d.buffer(rgbaPitch(d.width)*d.height, heapReadback, resourceCopyDest)
		if err != nil {
			return err
		}
	}
	d.transition(backBuffer, resourceRenderTarget, resourceCopySource)
	d.copyTexture(placed(d.readback, d.width, d.height), copyLocation{resource: backBuffer})
	return nil
}

// ScreenshotRGBA is valid between frames after End has waited on the fence.
func (d *Device) ScreenshotRGBA() ([]byte, int, int, error) {
	if d.readback == 0 {
		return nil, 0, 0, errors.New("no D3D12 frame available for capture")
	}
	w, h := d.width, d.height
	pitch := rgbaPitch(w)
	data, err := mapBuffer(d.readback, pitch*h, true)
	if err != nil {
		return nil, 0, 0, err
	}
	result := make([]byte, w*h*4)
	for y := range h {
		copy(result[y*w*4:], data[y*pitch:y*pitch+w*4])
	}
	var noWrites [2]uintptr
	call(d.readback, 9, 0, uintptr(unsafe.Pointer(&noWrites)))
	return result, w, h, nil
}
