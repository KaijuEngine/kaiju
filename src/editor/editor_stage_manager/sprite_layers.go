package editor_stage_manager

import "kaijuengine.com/rendering"

// SpriteLayer is scoped to a Stage. Isolation is a temporary viewing aid and
// never changes entity activation or the lock flags saved on the Stage.
type SpriteLayer struct {
	Number int32
	Name   string
}

func (e *StageEntity) IsIsolatedOut() bool { return e.isolatedOut }

func (m *StageManager) IsolatedSpriteLayer() (SpriteLayer, bool) {
	if m.isolatedSpriteLayer == nil {
		return SpriteLayer{}, false
	}
	return *m.isolatedSpriteLayer, true
}

func (m *StageManager) IsolateSpriteLayer(layer *SpriteLayer) {
	m.isolatedSpriteLayer = nil
	if layer != nil {
		copy := *layer
		m.isolatedSpriteLayer = &copy
	}
	for _, e := range m.entities {
		m.syncSpriteVisibility(e)
	}
}

func (m *StageManager) SetSpritePreview(e *StageEntity, draws []rendering.Drawing) {
	e.spritePreview = draws
	m.syncSpriteVisibility(e)
}

func (m *StageManager) syncSpriteVisibility(e *StageEntity) {
	if len(e.spritePreview) == 0 || e.spritePreview[0].Order == nil {
		e.isolatedOut = false
		return
	}
	layer := m.isolatedSpriteLayer
	order := e.spritePreview[0].Order
	e.isolatedOut = layer != nil && (order.LayerName != layer.Name || order.Layer != layer.Number)
	if e.isolatedOut && m.IsSelected(e) {
		m.DeselectEntity(e)
	}
	visible := e.IsActive() && !e.isolatedOut && !e.IsDeleted()
	for _, draw := range e.spritePreview {
		if visible {
			draw.ShaderData.Activate()
		} else {
			draw.ShaderData.Deactivate()
		}
	}
	if pick := e.StageData.PickingShaderData; pick != nil && e.StageData.Mesh == nil {
		if visible && !e.IsLocked() {
			pick.Activate()
		} else {
			pick.Deactivate()
		}
	}
}
