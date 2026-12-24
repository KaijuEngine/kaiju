package engine

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// PixelsPerUnit is the project art scale, independent of display resolution.
func (h *Host) PixelsPerUnit() float32 {
	if h != nil && textures.ValidPPU(h.projectPPU) {
		return h.projectPPU
	}
	return textures.DefaultPixelsPerUnit
}

// SetPixelsPerUnit sets the project default before creating sprite controllers.
func (h *Host) SetPixelsPerUnit(ppu float32) {
	if textures.ValidPPU(ppu) {
		h.projectPPU = ppu
	}
}

// PixelsToWorld converts source art dimensions, independent of the camera.
func (h *Host) PixelsToWorld(px matrix.Vec2) matrix.Vec2 {
	return px.Scale(1 / matrix.Float(h.PixelsPerUnit()))
}

func (h *Host) WorldToPixels(size matrix.Vec2) matrix.Vec2 {
	return size.Scale(matrix.Float(h.PixelsPerUnit()))
}
