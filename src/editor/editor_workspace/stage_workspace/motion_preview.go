package stage_workspace

import (
	"log/slog"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/motion/motiondoc"
	"kaijuengine.com/engine/ui/markup/document"
	component "kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	"kaijuengine.com/rendering"
)

// The first Motion component on the inspected entity gets a private preview.
// Never draw an authored overlay over the editor or fire gameplay callbacks.
type motionPreview struct {
	image       *document.Element
	placeholder *rendering.Texture
	config      component.MotionEntityData
	player      *motiondoc.Playback
}

func (m *motionPreview) init(doc *document.Document) {
	m.image, _ = doc.GetElementById("motionPreview")
	if m.image != nil {
		m.placeholder = m.image.UI.ToPanel().Background()
		m.image.UI.Hide()
	}
}

func (m *motionPreview) close() {
	if m.player != nil {
		m.player.Close()
		m.player = nil
	}
	m.config = component.MotionEntityData{}
}

func (m *motionPreview) update(w *StageWorkspace, sel []*editor_stage_manager.StageEntity) {
	if m.image == nil || !w.isOpen || !w.Host.HasRenderer() {
		return
	}
	var cfg component.MotionEntityData
	if len(sel) == 1 {
		for _, entry := range sel[0].DataBindings() {
			if d, ok := entry.BoundData.(*component.MotionEntityData); ok {
				cfg = *d
				break
			}
		}
	}
	if cfg == m.config {
		return
	}
	values, err := component.Overrides(cfg.Parameters)
	if cfg.Validate() != nil || err != nil {
		m.close()
		m.config = cfg
		return
	}
	// Preserve the playhead and attachment for ordinary parameter edits.
	// A removed key must inherit the original authored default again.
	before := m.config
	before.Parameters = cfg.Parameters
	if m.player != nil && before == cfg {
		old, _ := component.Overrides(m.config.Parameters)
		for name := range values {
			delete(old, name)
		}
		if len(old) == 0 && m.player.Set(values) == nil {
			m.config = cfg
			return
		}
	}
	m.close()
	m.config = cfg
	p, err := motiondoc.NewPlayback(w.Host, string(cfg.Id), values)
	if err != nil {
		slog.Warn("loading Motion preview", "error", err)
		return
	}
	// Keep inspector memory bounded even for full-resolution signage.
	width, height := w.Host.Window.GameWidth(), w.Host.Window.GameHeight()
	if cfg.UsesDynamicTextures() {
		width, height = cfg.Width, cfg.Height
	}
	longest := max(width, height, 1)
	output, err := p.RenderToTexture(max(1, width*512/longest), max(1, height*512/longest))
	if err != nil {
		p.Close()
		slog.Warn("creating Motion preview", "error", err)
		return
	}
	m.player = p
	cfg.Configure(p)
	output.OnTextureChanged(func(tex *rendering.Texture) {
		if tex == nil {
			m.image.UI.Hide()
			tex = m.placeholder
		} else {
			m.image.UI.Show()
		}
		m.image.UI.ToImage().SetTexture(tex)
	})
}
