/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package gltfcodec

import (
	"encoding/binary"
	"errors"
	"io"
	"math/bits"
)

// KHR_meshopt_compression, Appendix A. A block contains up to 8 KiB
// of vertices, grouped by byte position. Decode one 32-bit channel at
// a time to keep scratch space independent of the vertex stride.
func meshoptAttributes(src []byte, count, stride int, current bool) ([]byte, error) {
	if len(src) == 0 || src[0] != 0xa0 && (src[0] != 0xa1 || !current) {
		return nil, errors.New("invalid attribute stream header")
	}
	v1 := src[0] == 0xa1
	blockSize := min(256, (8192/stride)&^15)
	blocks := (count + blockSize - 1) / blockSize
	controlLen, tailSize, minPad := 0, stride, 32
	if v1 {
		controlLen = stride / 4
		tailSize += controlLen
		minPad = 24
	}
	end := len(src) - max(minPad, tailSize)
	// v0 requires at least one header per lane, v1 a control per channel.
	if end < 1+blocks*stride/4 {
		return nil, io.ErrUnexpectedEOF
	}
	previous := src[len(src)-tailSize:]
	channels := previous[stride:]
	data := src[1:end]
	dst := make([]byte, count*stride)
	var lanes [4][256]byte
	for base := 0; base < count; base += blockSize {
		n := min(blockSize, count-base)
		if len(data) < controlLen {
			return nil, io.ErrUnexpectedEOF
		}
		control := data[:controlLen]
		data = data[controlLen:]
		for offset := 0; offset < stride; offset += 4 {
			var mode byte
			var kinds byte
			if v1 {
				mode = channels[offset/4]
				kinds = control[offset/4]
			}
			for j := range lanes {
				var err error
				data, err = meshoptLane(data, lanes[j][:], n, v1, kinds&3)
				if err != nil {
					return nil, err
				}
				kinds >>= 2
			}
			if !meshoptChannel(dst[base*stride+offset:], previous[offset:], &lanes, n, stride, mode) {
				return nil, errors.New("invalid attribute channel mode")
			}
		}
		previous = dst[(base+n-1)*stride:]
	}
	if len(data) != 0 {
		return nil, errors.New("unused attribute data")
	}
	return dst, nil
}

func meshoptLane(src, out []byte, n int, v1 bool, kind byte) ([]byte, error) {
	widths := [4]byte{0, 2, 4, 8}
	if v1 {
		switch kind {
		case 0:
			widths = [4]byte{0, 1, 2, 4}
		case 1:
			widths = [4]byte{1, 2, 4, 8}
		case 2:
			clear(out[:n])
			return src, nil
		case 3:
			if len(src) < n {
				return nil, io.ErrUnexpectedEOF
			}
			copy(out[:n], src)
			return src[n:], nil
		}
	}
	groups := (n + 15) / 16
	h := (groups + 3) / 4
	if len(src) < h {
		return nil, io.ErrUnexpectedEOF
	}
	header := src[:h]
	src = src[h:]
	for g := range groups {
		width := widths[(header[g/4]>>(2*(g%4)))&3]
		group := out[16*g : 16*g+16]
		size := int(width) * 2
		if len(src) < size {
			return nil, io.ErrUnexpectedEOF
		}
		packed := src[:size]
		src = src[size:]
		switch width {
		case 0:
			clear(group)
		case 8:
			copy(group, packed)
		default:
			// One-bit groups are LSB-first. Other groups are MSB-first.
			// An all-ones value escapes to a literal after the packed data.
			mask := byte(1<<width) - 1
			for j := range group {
				bit := j * int(width)
				shift := bit % 8
				if width != 1 {
					shift = 8 - int(width) - shift
				}
				value := (packed[bit/8] >> shift) & mask
				if value == mask {
					if len(src) == 0 {
						return nil, io.ErrUnexpectedEOF
					}
					value, src = src[0], src[1:]
				}
				group[j] = value
			}
		}
	}
	return src, nil
}

func meshoptChannel(dst, previous []byte, lanes *[4][256]byte, n, stride int, mode byte) bool {
	switch mode & 15 {
	case 0: // independent byte deltas
		for j := range lanes {
			v := previous[j]
			for i, d := range lanes[j][:n] {
				v += byte(unzigzag(uint32(d)))
				dst[i*stride+j] = v
			}
		}
	case 1: // pairs of 16-bit deltas
		for _, j := range [...]int{0, 2} {
			v := binary.LittleEndian.Uint16(previous[j:])
			for i := range n {
				d := uint32(lanes[j][i]) | uint32(lanes[j+1][i])<<8
				v += uint16(unzigzag(d))
				binary.LittleEndian.PutUint16(dst[i*stride+j:], v)
			}
		}
	case 2: // rotated 32-bit XOR deltas
		v := binary.LittleEndian.Uint32(previous)
		for i := range n {
			d := uint32(lanes[0][i]) | uint32(lanes[1][i])<<8 | uint32(lanes[2][i])<<16 | uint32(lanes[3][i])<<24
			v ^= bits.RotateLeft32(d, -int(mode>>4))
			binary.LittleEndian.PutUint32(dst[i*stride:], v)
		}
	default:
		return false
	}
	return true
}
