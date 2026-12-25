//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"math"
	"math/bits"
	"syscall"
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
	scalarCall(staging, 9, 0, 0) // Unmap, whole buffer written.
	return staging, nil
}

// Small, frequent updates reuse the frame's mapped pages. Stream large
// assets through dedicated uploads so one large texture does not permanently
// grow the arena. Bound pending staging memory during bulk asset loading.
func (d *Device) stageUpload(n int, write func([]byte)) (uintptr, int, error) {
	if !d.recording {
		const batchBytes = 32 << 20
		if d.preparing && d.uploadBytes > 0 && d.uploadBytes+n > batchBytes {
			if err := d.wait(); err != nil {
				return 0, 0, err
			}
		}
		if err := d.prepareFrame(); err != nil {
			return 0, 0, err
		}
		d.uploadBytes += n
		if n >= 1<<20 {
			staging, err := d.upload(n, write)
			if err != nil {
				return 0, 0, err
			}
			d.retire(staging)
			return staging, 0, nil
		}
	}
	// Page offsets are 256-byte aligned. Texture footprints require 512.
	page, offset, err := d.stageReserved(nil, n+256)
	if err != nil {
		return 0, 0, err
	}
	offset = (offset + 511) &^ 511
	write(page.mapped[offset : offset+n])
	return page.resource, offset, nil
}

type Mesh struct {
	owner                   *Device
	buffer, address         uintptr
	vertexCount, indexCount uint32
}

const meshRead = 0x1 | 0x2 // VERTEX_AND_CONSTANT_BUFFER | INDEX_BUFFER

// Vertices and optional 32-bit indices share one device-local allocation.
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
	write := func(data []byte) {
		copy(data, unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(vertices))), vb))
		copy(data[vb:], unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(indices))), ib))
	}
	staging, offset, err := d.stageUpload(vb+ib, write)
	if err != nil {
		return nil, err
	}
	gpu, err := d.buffer(vb+ib, heapDefault, resourceCopyDest)
	if err != nil {
		return nil, err
	}
	scalarCall(d.list, 15, gpu, 0, staging, uintptr(offset), uintptr(vb+ib)) // CopyBufferRegion
	d.transition(gpu, resourceCopyDest, meshRead)
	return &Mesh{owner: d, buffer: gpu, address: scalarCall(gpu, 11), vertexCount: uint32(len(vertices)), indexCount: uint32(len(indices))}, nil
}

// UpdateVertices preserves the index stream. Ordered copies on the direct
// queue complete after prior draws and before the next frame uses this mesh.
func (d *Device) UpdateVertices(m *Mesh, vertices []Vertex) error {
	if m == nil || m.owner != d || m.buffer == 0 || len(vertices) != int(m.vertexCount) {
		return errors.New("invalid D3D12 vertex refresh")
	}
	n := len(vertices) * int(unsafe.Sizeof(Vertex{}))
	staging, offset, err := d.stageUpload(n, func(dst []byte) {
		copy(dst, unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(vertices))), n))
	})
	if err != nil {
		return err
	}
	d.transition(m.buffer, meshRead, resourceCopyDest)
	scalarCall(d.list, 15, m.buffer, 0, staging, uintptr(offset), uintptr(n))
	d.transition(m.buffer, resourceCopyDest, meshRead)
	return nil
}

func (m *Mesh) bind(list uintptr) uint32 {
	// D3D12_VERTEX_BUFFER_VIEW and D3D12_INDEX_BUFFER_VIEW share this layout.
	type view struct {
		address               uintptr
		bytes, strideOrFormat uint32
	}
	const stride = uint32(unsafe.Sizeof(Vertex{}))
	v := view{m.address, m.vertexCount * stride, stride}
	syscall.SyscallN(method(list, 44), list, 0, 1, uintptr(unsafe.Pointer(&v))) // IASetVertexBuffers
	if m.indexCount != 0 {
		i := view{v.address + uintptr(v.bytes), m.indexCount * 4, formatR32Uint}
		syscall.SyscallN(method(list, 43), list, uintptr(unsafe.Pointer(&i))) // IASetIndexBuffer
	}
	return m.indexCount
}

func (m *Mesh) Close() {
	if m != nil {
		m.owner.retire(m.buffer)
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

func (d *Device) copyTexture(dst, src copyLocation) {
	syscall.SyscallN(method(d.list, 16), d.list, uintptr(unsafe.Pointer(&dst)), 0, 0, 0, uintptr(unsafe.Pointer(&src)), 0) // CopyTextureRegion
}

type Texture struct {
	viewID           uint64 // Assigned on first cached bind, cleared with the resource.
	owner            *Device
	firstMip, levels uint32
	image            uintptr
	width, height    int
	linear           bool
	depthSRV         bool
	grayView         bool
	format           uint32
}

// NewTexture uploads one tightly packed RGBA8 level before frame recording.
func (d *Device) NewTexture(pixels []byte, w, h int, linear bool) (*Texture, error) {
	return d.NewTexture2D(pixels, w, h, formatRGBA8UNorm, linear, false)
}

func (d *Device) NewTexture2D(pixels []byte, w, h int, format uint32, linear, gray bool) (*Texture, error) {
	return d.NewTextureLevels(pixels, w, h, format, linear, gray, 1)
}

func (d *Device) NewTextureLevels(pixels []byte, w, h int, format uint32, linear, gray bool, levels uint32) (*Texture, error) {
	bpp := texelSize(format)
	if d.recording || !validSize(w, h) || bpp == 0 || len(pixels) != w*h*bpp {
		return nil, errors.New("invalid D3D12 texture format, dimensions or data length")
	}
	var flags uint32
	if levels > 1 {
		flags = 1
	} // ALLOW_RENDER_TARGET for per-level downsampling
	full := uint32(bits.Len(uint(max(w, h))))
	if levels == 0 || levels > full {
		return nil, errors.New("invalid D3D12 mip count")
	}
	row := w * bpp
	pitch := (row + 255) &^ 255
	staging, offset, err := d.stageUpload(pitch*h, func(dst []byte) {
		for y := range h {
			copy(dst[y*pitch:], pixels[y*row:(y+1)*row])
		}
	})
	if err != nil {
		return nil, err
	}
	image, err := d.newResource(heapDefault, resourceDesc{
		dimension: 3, width: uint64(w), height: uint32(h), depthOrArraySize: 1, mipLevels: uint16(levels), flags: flags,
		format: format, sampleCount: 1,
	}, resourceCopyDest, 0)
	if err != nil {
		return nil, err
	}
	src := footprint(staging, format, w, h)
	src.offset = uint64(offset)
	d.copyTexture(copyLocation{resource: image}, src)
	d.transition(image, resourceCopyDest, targetRead)
	t := &Texture{owner: d, image: image, linear: linear, width: w, height: h, format: format, grayView: gray, levels: levels}
	if err := d.GenerateMips(t); err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

// NewBC7 uploads a prefiltered mip pyramid. D3D12 addresses block rows,
// with 256-byte row pitches and 512-byte aligned subresource offsets.
func (d *Device) NewBC7(levels [][]byte, w, h int, srgb, linear bool) (*Texture, error) {
	if d.recording || !validSize(w, h) || w%4 != 0 || h%4 != 0 || len(levels) < 1 || len(levels) > bits.Len(uint(max(w, h))) {
		return nil, errors.New("invalid BC7 texture")
	}
	format := uint32(98)
	if srgb {
		format = 99
	}
	footprints := make([]copyLocation, len(levels))
	size := 0
	for i, level := range levels {
		x, y := max(1, w>>i), max(1, h>>i)
		row, rows := (x+3)/4*16, (y+3)/4
		if len(level) != row*rows {
			return nil, errors.New("invalid BC7 mip length")
		}
		pitch := (row + 255) &^ 255
		footprints[i] = copyLocation{kind: 1, format: format, width: uint32((x + 3) &^ 3), height: uint32((y + 3) &^ 3), depth: 1, rowPitch: uint32(pitch), offset: uint64(size)}
		size += (pitch*rows + 511) &^ 511
	}
	buf, offset, err := d.stageUpload(size, func(dst []byte) {
		for i, fp := range footprints {
			row := int(fp.width) * 4
			for j := range int(fp.height) / 4 {
				copy(dst[int(fp.offset)+j*int(fp.rowPitch):], levels[i][j*row:(j+1)*row])
			}
		}
	})
	if err != nil {
		return nil, err
	}
	image, err := d.newResource(heapDefault, resourceDesc{dimension: 3, width: uint64(w), height: uint32(h), depthOrArraySize: 1, mipLevels: uint16(len(levels)), format: format, sampleCount: 1}, resourceCopyDest, 0)
	if err != nil {
		return nil, err
	}
	for i, src := range footprints {
		src.resource = buf
		src.offset += uint64(offset)
		d.copyTexture(copyLocation{resource: image, offset: uint64(i)}, src)
	}
	d.transition(image, resourceCopyDest, targetRead)
	return &Texture{owner: d, image: image, linear: linear, width: w, height: h, format: format, levels: uint32(len(levels))}, nil
}

func (t *Texture) Close() {
	if t != nil {
		t.owner.retire(t.image)
		*t = Texture{}
	}
}

type resources struct {
	activeColor, activeDepth *Target
	scenes                   map[[2]int]*sceneImages
	scene                    *sceneImages
	selection                screenPass
}

func (d *Device) destroyResources() {
	for _, s := range d.scenes {
		s.close()
	}
	d.scenes = nil
	d.scene = nil
	d.selection.close()
}

// ScreenshotRGBA transfers only on explicit request. The one-time readback
// drains the ordered queue and never accesses a previously presented buffer.
func (d *Device) ScreenshotRGBA() ([]byte, int, int, error) {
	if !d.presented || d.recording {
		return nil, 0, 0, errors.New("no D3D12 frame available for capture")
	}
	data, err := d.ReadTexture(&d.frameColor.Texture, 0, 0, d.width, d.height)
	if err != nil {
		return nil, 0, 0, err
	}
	return data, d.width, d.height, nil
}
