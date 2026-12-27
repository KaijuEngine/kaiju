package engine

import (
	"encoding/json"
	"fmt"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

func (h *Host) loadProjectPixelScale() error {
	if !h.assetDatabase.Exists(textures.ProjectPPUKey) {
		return nil
	}
	raw, err := h.assetDatabase.Read(textures.ProjectPPUKey)
	if err != nil {
		return err
	}
	var ppu float32
	if err := json.Unmarshal(raw, &ppu); err != nil {
		return err
	}
	if !textures.ValidPPU(ppu) {
		return fmt.Errorf("invalid project pixels per unit: %v", ppu)
	}
	h.SetPixelsPerUnit(ppu)
	return nil
}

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
