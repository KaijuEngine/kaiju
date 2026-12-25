// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	_ "embed"
	"errors"

	"kaijuengine.com/rendering/gi/incident"
)

//go:generate glslc --target-env=vulkan1.1 -O -DINTERVAL_TRANSFER -o interval_transfer.spv transfer_device.comp
//go:generate spirv-val --target-env vulkan1.1 interval_transfer.spv

// IntervalTransferShader uses DevicePieceTransferPush and the same two
// 64-lane dispatches as PacketTransferShader. A gather lane owns one tap
// and directly sums all lit members of each interval in its row.
//
//go:embed interval_transfer.spv
var IntervalTransferShader []byte

// PackIntervalTransfer uploads the unmodified NewIntervalRanges layout
// after checking its directory, same-face runs and total mass. The caller
// supplies the visibility certificate via the geometry-built rows and must
// rebuild when geometry or materials change. Empty rows publish black.
// The allocation must not alias the inputs. Discard it on any failure.
// Device memory is only written and no input slices are retained.
func PackIntervalTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height int, offsets, words []uint32, allocate func(int) []uint32) error {
	return packIntervalTransfer(faces, materials, basis, taps, width, height, offsets, words, 5_250_000, allocate)
}

// PackFluxTransfer allows more splits in total, preserving the exact
// interval ABI, maximum number of accumulated terms and gain constraints.
func PackFluxTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height int, offsets, words []uint32, allocate func(int) []uint32) error {
	return packIntervalTransfer(faces, materials, basis, taps, width, height, offsets, words, 6_000_000, allocate)
}

func packIntervalTransfer(faces []incident.Triangle, materials []MaterialFace, basis []Query, taps []uint32, width, height int, offsets, words []uint32, limit int, allocate func(int) []uint32) error {
	// Match BuildDeviceIntervalRows. Each nonnegative contribution sees
	// at most 64 member additions, a divide, a multiply and 1024 additions.
	// FP32 gamma(1090) < 0.000066, or < 4.4 of the 32 units of headroom
	// at DevicePieceTransferPush's 65472 publication limit.
	if len(taps) > 40000 || len(words) > limit {
		return errors.New("firsthit: device interval capacity exceeded")
	}
	if err := intervalDirectory(len(taps), offsets, words, 1024); err != nil {
		return err
	}
	rows := intervalRows{words: words}
	if err := rows.validate(len(faces), len(taps), basis, offsets); err != nil {
		return err
	}
	// Header 7 points at the offsets. All offsets are relative to the
	// payload immediately following the final sentinel. Stride is zero.
	links, err := allocateBasisTransfer(faces, materials, basis, taps, width, height, 0, len(offsets)+len(words), len(words), allocate)
	if err != nil {
		return err
	}
	copy(links, offsets)
	copy(links[len(offsets):], words)
	return nil
}
