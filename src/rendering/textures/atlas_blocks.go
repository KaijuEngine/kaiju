// Copyright (c) 2015-present Brent Farris. MIT License.

package textures

import (
	"encoding/binary"
	"errors"
	"image"
	"math/bits"
)

// A virtual atlas always stores UNORM pixels. Decoding the color space is
// part of the material so data, alpha, and color layers can share an image.
const (
	AtlasRGBA = "rgba8"
	AtlasBC3  = "bc3"
	AtlasASTC = "astc4x4"
)

// EncodeAtlasRegion writes one 16-byte block per 4x4 texels, from an
// independently replaceable physical page. Keep the whole bordered page
// block-aligned so writes never change a neighboring resident page.
func EncodeAtlasRegion(src *image.NRGBA, r image.Rectangle, format string) ([]byte, error) {
	if src == nil || r.Empty() || !r.In(src.Rect) || (format != AtlasBC3 && format != AtlasASTC) ||
		((r.Min.X-src.Rect.Min.X)|(r.Min.Y-src.Rect.Min.Y)|r.Dx()|r.Dy())&3 != 0 ||
		src.Rect.Dx() > len(src.Pix)/4 || src.Stride < src.Rect.Dx()*4 || src.Rect.Dy()-1 > (len(src.Pix)-src.Rect.Dx()*4)/src.Stride {
		return nil, errors.New("expected a 4x4 aligned RGBA atlas region")
	}
	out := make([]byte, BlockBytes(r.Dx(), r.Dy()))
	offset := 0
	for y := r.Min.Y; y < r.Max.Y; y += 4 {
		for x := r.Min.X; x < r.Max.X; x += 4 {
			var pixels [64]byte
			p := src.PixOffset(x, y)
			for row := range 4 {
				copy(pixels[row*16:], src.Pix[p:p+16])
				p += src.Stride
			}
			dst := out[offset : offset+16]
			if format == AtlasBC3 {
				encodeAtlasBC3(dst, &pixels)
			} else {
				encodeAtlasASTC(dst, &pixels)
			}
			offset += 16
		}
	}
	return out, nil
}

// Approximate the color axis by two farthest-point sweeps. BC3 stores alpha
// independently. ASTC's single plane includes alpha in the projection.
func atlasEndpoints(p *[64]byte, rgba bool) (a, b [4]int) {
	for i := range 4 {
		a[i] = int(p[i])
	}
	for range 2 {
		best := -1
		for i := 0; i < 64; i += 4 {
			r, g, blue := int(p[i])-a[0], int(p[i+1])-a[1], int(p[i+2])-a[2]
			score := r*r + g*g + blue*blue
			if rgba {
				d := int(p[i+3]) - a[3]
				score += d * d
			}
			if score > best {
				best = score
				b = [4]int{int(p[i]), int(p[i+1]), int(p[i+2]), int(p[i+3])}
			}
		}
		a, b = b, a
	}
	return
}

// Select one of four endpoint weights for each texel, in raster order.
func atlasWeights(p *[64]byte, a, b [4]int, rgba bool) uint32 {
	dr, dg, db, da := b[0]-a[0], b[1]-a[1], b[2]-a[2], b[3]-a[3]
	if !rgba {
		da = 0
	}
	scale := dr*dr + dg*dg + db*db + da*da
	if scale == 0 {
		return 0
	}
	bias := scale/2 - 3*(a[0]*dr+a[1]*dg+a[2]*db+a[3]*da)
	var out uint32
	for i := range 16 {
		q := 4 * i
		d := (3*(int(p[q])*dr+int(p[q+1])*dg+int(p[q+2])*db+int(p[q+3])*da) + bias) / scale
		d = max(0, min(3, d))
		if !rgba {
			d = [4]int{0, 2, 3, 1}[d]
		}
		out |= uint32(d) << (i * 2)
	}
	return out
}

func atlas565(c [4]int) uint16 {
	return uint16(((c[0]*31+127)/255)<<11 | ((c[1]*63+127)/255)<<5 | (c[2]*31+127)/255)
}

func encodeAtlasBC3(dst []byte, p *[64]byte) {
	hi, lo := int(p[3]), int(p[3])
	for i := 7; i < 64; i += 4 {
		hi = max(hi, int(p[i]))
		lo = min(lo, int(p[i]))
	}
	alpha := uint64(hi | lo<<8)
	if hi != lo {
		for i := range 16 {
			w := ((hi-int(p[4*i+3]))*7 + (hi-lo)/2) / (hi - lo)
			idx := [8]uint64{0, 2, 3, 4, 5, 6, 7, 1}[w]
			alpha |= idx << (16 + i*3)
		}
	}
	binary.LittleEndian.PutUint64(dst, alpha)
	a, b := atlasEndpoints(p, false)
	binary.LittleEndian.PutUint16(dst[8:], atlas565(a))
	binary.LittleEndian.PutUint16(dst[10:], atlas565(b))
	binary.LittleEndian.PutUint32(dst[12:], atlasWeights(p, a, b, false))
}

func encodeAtlasASTC(dst []byte, p *[64]byte) {
	a, b := atlasEndpoints(p, true)
	if a[0]+a[1]+a[2] > b[0]+b[1]+b[2] {
		a, b = b, a
	}
	// Khronos Data Format Spec §23.10–12. Mode 0x42 selects a 4x4 grid
	// with two-bit weights. One partition, CEM 12 stores direct RGBA pairs.
	// Weights start at the high end of the block in reversed bit order.
	var endpoints uint64
	for i := range 4 {
		endpoints |= uint64(a[i]|b[i]<<8) << (16 * i)
	}
	binary.LittleEndian.PutUint64(dst, 0x18042|endpoints<<17)
	binary.LittleEndian.PutUint64(dst[8:], endpoints>>47|uint64(bits.Reverse32(atlasWeights(p, a, b, true)))<<32)
}
