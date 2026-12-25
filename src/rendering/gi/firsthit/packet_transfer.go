// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	_ "embed"
	"errors"
	"math/bits"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

//go:generate glslc --target-env=vulkan1.1 -O -DPACKET_TRANSFER -o packet_transfer.spv transfer_device.comp
//go:generate spirv-val --target-env vulkan1.1 packet_transfer.spv

// PacketTransferShader uses DevicePieceTransferPush and the same two
// dispatches as DeviceTransferShader. Each gather lane owns one tap.
//
//go:embed packet_transfer.spv
var PacketTransferShader []byte

// PackPacketTransfer writes the original blockers and current material
// samples in basis order. No CPU visibility traversal or retained links.
// The caller supplies geometry-certified membership via fill, in tap order.
// Each row starts zeroed and contains stride words of mass:11 mask:8 id:13.
// An all-zero word contributes nothing. Allocation must be readable and
// writable, and must be discarded if either packing or validation fails.
func PackPacketTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height, stride int, fill func([]uint32) error, allocate func(words int) []uint32) error {
	return packPackets(faces, materials, basis, taps, width, height, stride, fill, allocate, false)
}

// StreamPacketTransfer validates a bounded group of adjacent rows in host
// memory before copying to write-combined device storage. fill must write
// every word of each batch in order, including padding.
func StreamPacketTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height, stride int, fill func([]uint32) error, allocate func(words int) []uint32) error {
	return packPackets(faces, materials, basis, taps, width, height, stride, fill, allocate, true)
}

func allocatePacketTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height, stride, linkWords, payloadWords int, allocate func(words int) []uint32) ([]uint32, error) {
	if stride != 128 && stride != 384 {
		return nil, errors.New("firsthit: invalid packet stride")
	}
	return allocateBasisTransfer(faces, materials, basis, taps, width, height, stride, linkWords, payloadWords, allocate)
}

func allocateBasisTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height, stride, linkWords, payloadWords int, allocate func(int) []uint32) ([]uint32, error) {
	limits := transferLimits(true)
	if allocate == nil || !limits.extent(width, height) ||
		len(faces) == 0 || len(faces) > 65536 || len(materials) != len(faces) ||
		len(basis) == 0 || len(basis) > limits.donors || len(taps) == 0 || len(taps) > limits.rows || len(taps) > width*height {
		return nil, errors.New("firsthit: invalid packet transfer dimensions")
	}
	if _, err := planMaterials(materials); err != nil {
		return nil, err
	}
	for _, q := range basis {
		if q.Face >= uint32(len(faces)) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return nil, errors.New("firsthit: packet donor outside triangle")
		}
	}
	samples, links, err := allocateDeviceTransfer(faces, taps, width, height, len(basis), stride, linkWords, payloadWords, allocate)
	if err != nil {
		return nil, err
	}
	for i, q := range basis {
		p := faces[q.Face].P
		u, v := p[1].Subtract(p[0]), p[2].Subtract(p[0])
		n := u.Cross(v).Normal()
		extent := matrix.Vec3Max(p[0].Abs(), p[1].Abs(), p[2].Abs())
		lift := n.Scale(max(1e-6, 16*0x1p-23*n.Abs().Dot(extent)))
		pos := p[0].Add(u.Scale(q.U)).Add(v.Scale(q.V))
		rho, emission := materials[q.Face].Sample(q.U, q.V)
		d := transferDonor{pos, n, pos.Add(lift), rho, emission}
		if !d.deviceRange() {
			return nil, errors.New("firsthit: packet donor outside supported range")
		}
		d.packDevice(samples[15*i:])
	}
	return links, nil
}

func packPackets(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height, stride int, fill func([]uint32) error, allocate func(words int) []uint32, stream bool) error {
	if fill == nil {
		return errors.New("firsthit: missing packet fill")
	}
	links, err := allocatePacketTransfer(faces, materials, basis, taps, width, height, stride, len(taps)*stride, 0, allocate)
	if err != nil {
		return err
	}
	if stream {
		buf := make([]uint32, stride*128)
		for start := 0; start < len(links); start += len(buf) {
			row := buf[:min(len(buf), len(links)-start)]
			clear(row)
			if err := fill(row); err != nil {
				return err
			}
			if err := validatePackets(row, stride, len(basis)); err != nil {
				return err
			}
			copy(links[start:], row)
		}
		return nil
	}
	clear(links)
	if err := fill(links); err != nil {
		return err
	}
	return validatePackets(links, stride, len(basis))
}

func validatePackets(links []uint32, stride, donors int) error {
	for i := range len(links) / stride {
		var mass uint64
		for _, word := range links[i*stride:][:stride] {
			if word == 0 {
				continue
			}
			mask := uint8(word >> 13)
			last := int(word&8191)*8 + bits.Len8(mask)
			if mask == 0 || last > donors || word>>21 == 0 {
				return errors.New("firsthit: invalid packet membership or mass")
			}
			mass += packetUnits(word)
		}
		if mass > 1<<36 {
			return errors.New("firsthit: packet row exceeds unit mass")
		}
	}
	return nil
}

// The 5-bit exponent is biased by 31. Integer multiples of 2^-36 are
// exact for both subnormals and normals, even at the maximum row length.
func packetUnits(word uint32) uint64 {
	e, m := word>>27, uint64((word>>21)&63)
	if e == 0 {
		return m
	}
	return (64 + m) << (e - 1)
}
