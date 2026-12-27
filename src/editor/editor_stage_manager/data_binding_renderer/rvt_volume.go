package data_binding_renderer

import (
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	stage "kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine_entity_data/content_id"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type rvtPreview struct {
	config                        material.RVTVolume
	detach                        func()
	bounds                        matrix.Transform
	wire                          rendering.DrawInstance
	selected                      bool
	destroy, activate, deactivate events.Id
}

type rvtVolumes map[*entity_data_binding.EntityDataEntry]*rvtPreview

var stageRVTVolumes = make(rvtVolumes)

func init() { AddRenderer(material.RVTVolumeKey(), stageRVTVolumes) }

func ReloadRVT(host *engine.Host, m *stage.StageManager, id string) {
	if id == "" || m == nil {
		return
	}
	for _, e := range m.List() {
		for _, entry := range e.DataBindingsByKey(material.RVTVolumeKey()) {
			if p := stageRVTVolumes[entry]; p != nil && string(p.config.Asset) == id {
				p.stop()
				p.start(host, e)
			}
		}
	}
}

func (r rvtVolumes) Attached(h *engine.Host, m *stage.StageManager, e *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	if r[entry] != nil {
		return
	}
	p := &rvtPreview{}
	p.bounds.SetupRawTransform()
	p.selected = m != nil && m.IsSelected(e)
	r[entry] = p
	p.destroy = e.OnDestroy.Add(func() { p.clearWire(); delete(r, entry) })
	p.activate = e.OnActivate.Add(func() { p.start(h, e) })
	p.deactivate = e.OnDeactivate.Add(p.stop)
	r.Update(h, e, entry)
}

func (p *rvtPreview) stop() {
	if p.detach != nil {
		p.detach()
		p.detach = nil
	}
}

func (p *rvtPreview) start(h *engine.Host, e *stage.StageEntity) {
	if !p.config.Enabled || p.config.Asset == "" || p.detach != nil || !e.IsActive() {
		return
	}
	var err error
	p.detach, err = material.AttachRVTVolume(h, &e.Entity, p.config)
	if err != nil {
		slog.Warn("RVT volume preview failed", "error", err)
	}
}

func (r rvtVolumes) Detatched(_ *engine.Host, _ *stage.StageManager, e *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	if p := r[entry]; p != nil {
		delete(r, entry)
		p.clearWire()
		e.OnDestroy.Remove(p.destroy)
		e.OnActivate.Remove(p.activate)
		e.OnDeactivate.Remove(p.deactivate)
		p.stop()
	}
}

func (p *rvtPreview) clearWire() {
	if p.wire != nil {
		p.wire.Destroy()
		p.wire = nil
	}
}

// Volume corners are absolute even if the owning Stage entity is parented.
// Reuse a single unit cube and resize the drawing during inspector edits.
func (p *rvtPreview) drawBounds(h *engine.Host) {
	if !p.selected {
		return
	}
	lo, hi := p.config.Minimum, p.config.Maximum
	size := hi.Subtract(lo)
	if size.IsInf(0) || size.IsNaN() || size[0] <= 0 || size[1] <= 0 || size[2] <= 0 {
		p.clearWire()
		return
	}
	p.bounds.SetWorldPosition(lo.Add(size.Scale(.5)))
	p.bounds.SetScale(size)
	if p.wire == nil && h.HasRenderer() {
		mesh := rendering.NewMeshWireCube(h.MeshCache(), "editor.rvt.bounds", matrix.ColorWhite())
		p.wire, _ = addWireDrawing(h, mesh, &p.bounds, matrix.NewColor(.1, .85, 1, 1))
	}
}

func (r rvtVolumes) Show(h *engine.Host, _ *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	if p := r[entry]; p != nil {
		p.selected = true
		p.drawBounds(h)
	}
}

func (r rvtVolumes) Hide(_ *engine.Host, _ *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	if p := r[entry]; p != nil {
		p.selected = false
		p.clearWire()
	}
}

func (r rvtVolumes) Update(h *engine.Host, e *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	p := r[entry]
	if p == nil {
		return
	}
	var c material.RVTVolume
	c.HidePrimitives, _ = entry.FieldValueByName("HidePrimitives").(bool)
	c.Asset, _ = entry.FieldValueByName("Asset").(content_id.RVT)
	c.Minimum, _ = entry.FieldValueByName("Minimum").(matrix.Vec3)
	c.Maximum, _ = entry.FieldValueByName("Maximum").(matrix.Vec3)
	c.Enabled, _ = entry.FieldValueByName("Enabled").(bool)
	if c != p.config {
		p.stop()
		p.config = c
		p.start(h, e)
		p.drawBounds(h)
	}
}
