// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"image"

	"kaijuengine.com/rendering/terrainvt"
	"kaijuengine.com/rendering/textures"
)

const rvtCompressShader = "rvt_compress.comp.spv"

// packRVTCompression follows packRVTPages' page-major, then layer-major
// ordering. All offsets are in uint32 words. The GPU reads the raster
// buffer directly, emitting one contiguous compressed image per layer.
func packRVTCompression(pages []terrainvt.RenderPage, format string) (metadata []uint32, outputWords int, groups [3]uint32, err error) {
	if len(pages) == 0 || len(pages) > 64 {
		return nil, 0, groups, errRVTBatchSize
	}
	var mode uint32
	switch format {
	case textures.AtlasBC3:
	case textures.AtlasASTC:
		mode = 1 << 31
	default:
		return nil, 0, groups, errors.New("unsupported RVT compression format")
	}
	metadata = make([]uint32, 0, len(pages)*12)
	inputWords := 0
	for _, p := range pages {
		if p.Tile == nil || p.Extended != nil && p.Surface == nil {
			return nil, 0, groups, errors.New("missing RVT layer for compression")
		}
		w, h := p.Tile.Rect.Dx(), p.Tile.Rect.Dy()
		if w <= 0 || h <= 0 || w > 272 || h > 272 || (w|h|p.AtlasOffset.X|p.AtlasOffset.Y|p.LayerHeight)&3 != 0 {
			return nil, 0, groups, errors.New("RVT compression requires full block-aligned layers")
		}
		groups[0] = max(groups[0], uint32((w+31)/32))
		groups[1] = max(groups[1], uint32((h+31)/32))
		for _, layer := range []*image.NRGBA{p.Tile, p.Surface, p.Extended} {
			if layer == nil {
				break
			}
			if layer.Rect.Dx() != w || layer.Rect.Dy() != h {
				return nil, 0, groups, errors.New("RVT compressed layers must have the same dimensions")
			}
			metadata = append(metadata, uint32(inputWords), uint32(outputWords), uint32(w), uint32(h)|mode)
			inputWords += w * h
			outputWords += textures.BlockBytes(w, h) / 4
			groups[2]++
		}
	}
	return metadata, outputWords, groups, nil
}
