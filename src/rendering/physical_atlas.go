package rendering

import (
	"errors"
	"image"

	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/textures"
)

// The physical pool can be compressed only if subregion transfers and
// filtered sampling are both legal. The page table always remains RGBA8.
func chooseAtlasFormat(bc, astc bool, features func(gpu_types.Format) gpu_types.FormatFeatureFlags) string {
	const required = gpu_types.FormatFeatureSampledImageBit | gpu_types.FormatFeatureSampledImageFilterLinearBit | gpu_types.FormatFeatureTransferDstBit | gpu_types.FormatFeatureTransferSrcBit
	if bc && features(gpu_types.FormatBc3UnormBlock)&required == required {
		return textures.AtlasBC3
	}
	if astc && features(gpu_types.FormatAstc4x4UnormBlock)&required == required {
		return textures.AtlasASTC
	}
	return textures.AtlasRGBA
}

// VirtualTextureFormat reports the device's preferred atlas format when
// compression is enabled. Individual assets can still request RGBA8.
func (g *GPUDevice) VirtualTextureFormat() string { return g.atlasFormat(true) }

func (g *GPUDevice) atlasFormat(compression bool) string {
	if !compression || g == nil || g.LogicalDevice.backend != nil || g.PhysicalDevice.handle == nil {
		return textures.AtlasRGBA
	}
	f := g.PhysicalDevice.Features
	return chooseAtlasFormat(f.TextureCompressionBC, f.TextureCompressionASTC_LDR, func(format gpu_types.Format) gpu_types.FormatFeatureFlags {
		return g.PhysicalDevice.FormatProperties(format).OptimalTilingFeatures
	})
}

func atlasGPUFormat(format string) gpu_types.Format {
	switch format {
	case textures.AtlasBC3:
		return gpu_types.FormatBc3UnormBlock
	case textures.AtlasASTC:
		return gpu_types.FormatAstc4x4UnormBlock
	default:
		return gpu_types.FormatR8g8b8a8Unorm
	}
}

func compressedAtlas(format string) bool {
	return format == textures.AtlasBC3 || format == textures.AtlasASTC
}

func atlasBytes(format string, w, h int) int {
	if compressedAtlas(format) {
		return textures.BlockBytes(w, h)
	}
	return w * h * 4
}

// PhysicalFormat and TextureGPUBytes report the actual base image storage
// chosen for a virtual texture, including unsupported-device fallbacks.
func (t *Texture) PhysicalFormat() string {
	if t != nil && compressedAtlas(t.atlasFormat) {
		return t.atlasFormat
	}
	return textures.AtlasRGBA
}

func (t *Texture) TextureGPUBytes() int {
	if t == nil {
		return 0
	}
	return atlasBytes(t.PhysicalFormat(), t.Width, t.Height)
}

// InsertVirtualAtlas accepts the tightly packed physical image built by a
// runtime volume. It must be independent of the integer indirection table.
func (t *TextureCache) InsertVirtualAtlas(key string, img *image.NRGBA, compression bool) (*Texture, error) {
	if img == nil || img.Rect.Empty() || img.Stride != img.Rect.Dx()*4 || len(img.Pix) != img.Stride*img.Rect.Dy() {
		return nil, errors.New("invalid physical atlas image")
	}
	format := t.device.atlasFormat(compression && (img.Rect.Dx()|img.Rect.Dy())&3 == 0)
	return t.streamImageAs(nil, key, img, textures.TextureFilterLinear, format), nil
}
