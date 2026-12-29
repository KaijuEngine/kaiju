package ui

import (
	"image"

	"golang.org/x/image/vector"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

const selectIconSize = 16

// Keep the native marks independent of editor fonts and asset packs. Each
// mask is rasterized once per texture cache and tinted by its image panel.
func selectIcon(host *engine.Host, key string, path ...matrix.Vec2) *rendering.Texture {
	if !host.HasRenderer() {
		return nil
	}
	cache := host.TextureCache()
	const filter = textures.TextureFilterLinear
	if tex, ok := cache.Find(key, filter); ok {
		return tex
	}
	// Keep a single high-resolution mask so live scale changes don't need to
	// replace the textures on existing controls.
	const density = 3
	const size = selectIconSize * density
	r := vector.NewRasterizer(size, size)
	r.MoveTo(float32(path[0].X())*density, float32(path[0].Y())*density)
	for _, point := range path[1:] {
		r.LineTo(float32(point.X())*density, float32(point.Y())*density)
	}
	r.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	r.Draw(mask, mask.Bounds(), image.White, image.Point{})
	pixels := make([]byte, size*size*4)
	for i, alpha := range mask.Pix {
		copy(pixels[i*4:], []byte{255, 255, 255, alpha})
	}
	tex, _ := cache.InsertRawTexture(key, pixels, size, size, filter)
	return tex
}

func selectChevron(host *engine.Host) *rendering.Texture {
	return selectIcon(host, "ui:select-chevron",
		matrix.Vec2{2.5, 6}, matrix.Vec2{3.5, 5}, matrix.Vec2{8, 9.5},
		matrix.Vec2{12.5, 5}, matrix.Vec2{13.5, 6}, matrix.Vec2{8, 11.5})
}

func selectCheck(host *engine.Host) *rendering.Texture {
	return selectIcon(host, "ui:select-check",
		matrix.Vec2{1.5, 8}, matrix.Vec2{2.75, 6.75}, matrix.Vec2{6, 10},
		matrix.Vec2{13, 3}, matrix.Vec2{14.25, 4.25}, matrix.Vec2{6, 12.5})
}
