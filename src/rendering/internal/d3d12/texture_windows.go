//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"errors"
	"syscall"
	"unsafe"
)

// DXGI_FORMAT values supported by the engine's uncompressed texture inputs.
const (
	RGBA32Float = 2
	RGBA16Float = 10
	RGBA8UNorm  = formatRGBA8UNorm
	RGBA8SRGB   = 29
	RG16Float   = 34
	RG8UNorm    = 49
	R16Float    = 54
	R8UNorm     = 61
)

func texelSize(format uint32) int {
	switch format {
	case R8UNorm:
		return 1
	case RG8UNorm, R16Float:
		return 2
	case RGBA8UNorm, RGBA8SRGB, RG16Float, formatR32Uint, 39: // R32_TYPELESS depth target
		return 4
	case RGBA16Float:
		return 8
	case RGBA32Float:
		return 16
	}
	return 0
}

func footprint(buffer uintptr, format uint32, w, h int) copyLocation {
	return copyLocation{resource: buffer, kind: 1, format: format, width: uint32(w), height: uint32(h),
		depth: 1, rowPitch: uint32((texelSize(format)*w + 255) &^ 255)}
}

func (t *Texture) contains(x, y, w, h int) bool {
	return t != nil && t.image != 0 && texelSize(t.format) != 0 && validSize(w, h) &&
		x >= 0 && y >= 0 && x <= t.width-w && y <= t.height-h
}

// ReadTexture returns tightly packed level-zero device texels between frames.
func (d *Device) ReadTexture(t *Texture, x, y, w, h int) ([]byte, error) {
	if d.device == 0 || d.recording || !t.contains(x, y, w, h) {
		return nil, errors.New("invalid D3D12 texture readback")
	}
	fp := footprint(0, t.format, w, h)
	box := [6]uint32{uint32(x), uint32(y), 0, uint32(x + w), uint32(y + h), 1}
	srcBox := &box
	offset := 0
	if t.depthSRV {
		// Depth/stencil subresources must be copied in their entirety.
		fp = footprint(0, t.format, t.width, t.height)
		srcBox = nil
		offset = int(fp.rowPitch)*y + x*4
	}
	n := int(fp.rowPitch) * int(fp.height)
	buf, err := d.buffer(n, heapReadback, resourceCopyDest)
	if err != nil {
		return nil, err
	}
	defer release(buf)
	if err = d.reset(); err != nil {
		return nil, err
	}
	fp.resource = buf
	src := copyLocation{resource: t.image, offset: uint64(t.firstMip)}
	d.transition(t.image, targetRead, resourceCopySource)
	syscall.SyscallN(method(d.list, 16), d.list, uintptr(unsafe.Pointer(&fp)), 0, 0, 0, uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(srcBox)))
	d.transition(t.image, resourceCopySource, targetRead)
	if err = d.submit(); err != nil {
		return nil, err
	}
	data, err := mapBuffer(buf, n, true)
	if err != nil {
		return nil, err
	}
	row := w * texelSize(t.format)
	out := make([]byte, row*h)
	for i := range h {
		copy(out[i*row:(i+1)*row], data[offset+i*int(fp.rowPitch):])
	}
	var noWrites [2]uintptr
	syscall.SyscallN(method(buf, 9), buf, 0, uintptr(unsafe.Pointer(&noWrites)))
	return out, nil
}

type Update struct {
	X, Y, Width, Height int
	Pixels              []byte
}

// WriteTexture records an ordered batch into one upload buffer. D3D12
// requires a 512-byte footprint offset and a 256-byte row pitch.
func (d *Device) WriteTexture(t *Texture, updates []Update) error {
	if len(updates) == 0 {
		return nil
	}
	if t == nil || t.depthSRV {
		return errors.New("invalid D3D12 texture write target")
	}
	bpp := texelSize(t.format)
	locations := make([]copyLocation, len(updates))
	n := 0
	for i, u := range updates {
		if !t.contains(u.X, u.Y, u.Width, u.Height) || len(u.Pixels) < u.Width*u.Height*bpp {
			return errors.New("invalid D3D12 texture update")
		}
		fp := footprint(0, t.format, u.Width, u.Height)
		fp.offset = uint64((n + 511) &^ 511)
		n = int(fp.offset) + int(fp.rowPitch)*u.Height
		locations[i] = fp
	}
	buf, err := d.upload(n, func(dst []byte) {
		for i, u := range updates {
			fp := locations[i]
			row := u.Width * bpp
			for j := range u.Height {
				copy(dst[int(fp.offset)+j*int(fp.rowPitch):], u.Pixels[j*row:(j+1)*row])
			}
		}
	})
	if err != nil {
		return err
	}
	defer release(buf)
	if err = d.reset(); err != nil {
		return err
	}
	dst := copyLocation{resource: t.image}
	d.transition(t.image, targetRead, resourceCopyDest)
	for i, u := range updates {
		src := locations[i]
		src.resource = buf
		syscall.SyscallN(method(d.list, 16), d.list, uintptr(unsafe.Pointer(&dst)), uintptr(u.X), uintptr(u.Y), 0, uintptr(unsafe.Pointer(&src)), 0)
	}
	d.transition(t.image, resourceCopyDest, targetRead)
	if err = d.submit(); err != nil {
		return err
	}
	return d.GenerateMips(t)
}
