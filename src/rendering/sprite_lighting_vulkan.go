package rendering

import "errors"

func (g *GPUDevice) prepareSpriteLights(state *globalUniformBufferSet, words []uint32) error {
	state.activeSpriteLights = false
	if len(words) == 0 {
		return nil
	}
	slot := &state.spriteLights[g.Painter.currentFrame]
	if len(words)*4 > int(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange) || !uploadRayWords(g, slot, words, 0) {
		return errors.New("cannot upload 2D light buffer")
	}
	state.activeSpriteLights = true
	return nil
}

func (g *GPUDevice) releaseSpriteLights(state *globalUniformBufferSet, deferred bool) {
	for i, b := range state.spriteLights {
		if b == nil {
			continue
		}
		if deferred {
			g.LogicalDevice.retireGeometryBlock(b)
		} else {
			b.destroy(g)
		}
		state.spriteLights[i] = nil
	}
	state.activeSpriteLights = false
}
