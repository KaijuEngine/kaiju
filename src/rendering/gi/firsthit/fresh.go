//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	_ "embed"
	"errors"

	"kaijuengine.com/rendering/gi/incident"
)

//go:generate glslc --target-env=vulkan1.2 -O -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o fresh.spv fresh.comp
//go:generate spirv-val --target-env vulkan1.2 fresh.spv

//go:embed fresh.spv
var FreshShader []byte

const FreshDirections = 16

// PackFresh stores the TLAS address, emission presence, original receivers
// and level-zero materials. Reuse the validated face layout, including
// lift and primitive order. No file, precomputed links or prior lighting.
func PackFresh(address uint64, faces []incident.Triangle, materials []MaterialFace, queries []Query, taps []uint32, width, height int, allocate func(int) []uint32) error {
	return packFresh(address, faces, materials, queries, taps, width, height, allocate, false)
}

//go:generate glslc --target-env=vulkan1.2 -O -DSTRATA -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o strata.spv fresh.comp
//go:generate spirv-val --target-env vulkan1.2 strata.spv

//go:embed strata.spv
var StrataShader []byte

// PackStrata reserves space for 16 exact-barycentric representatives
// per receiver. Dispatch the geometry builder before reading this range.
func PackStrata(address uint64, faces []incident.Triangle, materials []MaterialFace, queries []Query, taps []uint32, width, height int, allocate func(int) []uint32) error {
	return packFresh(address, faces, materials, queries, taps, width, height, allocate, true)
}

func packFresh(address uint64, faces []incident.Triangle, materials []MaterialFace, queries []Query, taps []uint32, width, height int, allocate func(int) []uint32, strata bool) error {
	if address == 0 || address%256 != 0 || allocate == nil || !transferLimits(true).extent(width, height) || len(queries) == 0 || len(queries) > pieceRows || len(queries) != len(taps) || len(taps) > width*height || len(faces) == 0 || len(faces) > 65535 || len(faces) != len(materials) {
		return errors.New("firsthit: invalid fresh scene")
	}
	layout, err := planMaterials(materials)
	if err != nil {
		return err
	}
	var emit uint32
	for _, m := range materials {
		if m.Material.Strength > deviceRadianceLimit {
			return errors.New("firsthit: emission out of range")
		}
		if m.Material.Strength > 0 {
			emit = 1
		}
	}
	for _, q := range queries {
		if int(q.Face) >= len(faces) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return errors.New("firsthit: invalid fresh receiver")
		}
	}
	at := 3 + 4*len(taps)
	if strata {
		at += 3 * FreshDirections * len(taps)
	}
	_, data, err := allocateDeviceTransfer(faces, taps, width, height, 0, FreshDirections, at+layout.size, at, allocate)
	if err != nil {
		return err
	}
	data[0], data[1], data[2] = uint32(address), uint32(address>>32), emit
	for i, q := range queries {
		putQuery(data[3+4*i:], faces, q)
	}
	layout.fill(data[at:], materials)
	return nil
}
