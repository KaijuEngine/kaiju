/******************************************************************************
 * MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)
 ******************************************************************************/

package gltfcodec

import (
	"encoding/binary"
	"errors"
	"math"
	"math/bits"

	"kaijuengine.com/matrix"
)

// Transform quantized components in place. These filters are part of the
// buffer encoding, before any glTF accessor normalization or sparse overlay.
func meshoptFilter(data []byte, stride int, filter string) error {
	if filter == "EXPONENTIAL" {
		for len(data) > 0 {
			v := int32(binary.LittleEndian.Uint32(data))
			exponent := int(v >> 24)
			mantissa := (v << 8) >> 8
			binary.LittleEndian.PutUint32(data, math.Float32bits(float32(math.Ldexp(float64(mantissa), exponent))))
			data = data[4:]
		}
		return nil
	}
	for len(data) > 0 {
		var q [4]int
		for j := range q {
			if stride == 4 {
				q[j] = int(int8(data[j]))
			} else {
				q[j] = int(int16(binary.LittleEndian.Uint16(data[2*j:])))
			}
		}
		switch filter {
		case "OCTAHEDRAL":
			if q[2] <= 0 {
				return errors.New("invalid octahedral scale")
			}
			// Unfold the negative hemisphere before normalizing. The fourth
			// component is independent (e.g. tangent handedness).
			x, y := q[0], q[1]
			z := q[2] - matrix.Abs(x) - matrix.Abs(y)
			if z < 0 {
				if x < 0 {
					x -= z
				} else {
					x += z
				}
				if y < 0 {
					y -= z
				} else {
					y += z
				}
			}
			v := matrix.Vec3{matrix.Float(x), matrix.Float(y), matrix.Float(z)}
			full := (1 << (2*stride - 1)) - 1
			for j, t := range v.Scale(matrix.Float(full) / v.Length()) {
				q[j] = int(matrix.Round(t))
			}
		case "QUATERNION":
			// The low two bits identify the omitted largest component.
			if q[3] < 0 {
				return errors.New("invalid quaternion scale")
			}
			major := q[3] & 3
			scale := matrix.Float(32767) / (matrix.Float(q[3]|3) * matrix.Sqrt(matrix.Float(2)))
			v := matrix.Vec3{matrix.Float(q[0]), matrix.Float(q[1]), matrix.Float(q[2])}.Scale(scale)
			for j, t := range v {
				q[(major+j+1)&3] = int(matrix.Round(t))
			}
			q[major] = int(matrix.Round(matrix.Sqrt(max(0, 32767*32767-v.LengthSquared()))))
		case "COLOR":
			// Y and alpha are unsigned. The top set bit in alpha encodes
			// the quantized range, the rest store alpha minus one bit.
			full := (1 << (2 * stride)) - 1
			y, co, cg, a := q[0]&full, q[1], q[2], q[3]&full
			if a == 0 {
				return errors.New("invalid color scale")
			}
			limit := (1 << bits.Len(uint(a))) - 1
			a = (a << 1 & limit) | (a & 1)
			// The filter specifies float32 intermediates even in F64 builds.
			// Resolve exact half ties like meshoptimizer's SIMD path.
			scale := float32(full) / float32(limit)
			for j, t := range [...]int{y + co - cg, y + cg, y - co - cg, a} {
				q[j] = int(math.RoundToEven(float64(float32(t) * scale)))
			}
		}
		for j, t := range q {
			if stride == 4 {
				data[j] = byte(t)
			} else {
				binary.LittleEndian.PutUint16(data[2*j:], uint16(t))
			}
		}
		data = data[stride:]
	}
	return nil
}
