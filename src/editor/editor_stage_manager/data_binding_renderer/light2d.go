package data_binding_renderer

import (
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/engine/systems/events"
	light2d "kaijuengine.com/engine_entity_data/engine_entity_data_light2d"
	shape "kaijuengine.com/engine_entity_data/engine_entity_data_shape2d"
	"kaijuengine.com/rendering"
)

type light2DPreview struct {
	light        light2d.Light2DEntityData
	caster       light2d.Occluder2DEntityData
	isCaster     bool
	current      shape.ShapeEntityData
	ready, valid bool
	source       light2d.Source
	remove       func()
	destroy      events.Id
}

type light2DRenderer map[*entity_data_binding.EntityDataEntry]*light2DPreview

func init() {
	r := make(light2DRenderer)
	AddRenderer(light2d.BindingKey(), r)
	AddRenderer(light2d.OccluderBindingKey(), r)
}

func (p *light2DPreview) read(e *editor_stage_manager.StageEntity) (rendering.Light2D, bool) {
	if e.IsDeleted() || !e.IsActive() || e.IsDestroyed() {
		return rendering.Light2D{}, false
	}
	// Shape tools can change or replace a sibling binding independently.
	var region shape.ShapeEntityData
	if p.isCaster || p.light.Kind == "polygon" {
		if !tileSettings(e, shape.BindingKey(), &region) {
			return rendering.Light2D{}, false
		}
	}
	if !p.ready || p.current != region {
		var err error
		if p.isCaster {
			p.source, err = p.caster.Source(&region)
		} else {
			p.source, err = p.light.Source(&region)
		}
		p.ready, p.valid, p.current = true, err == nil, region
	}
	if !p.valid {
		return rendering.Light2D{}, false
	}
	return p.source.Read(e.Transform.WorldMatrix()), true
}

func (r light2DRenderer) Attached(h *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if r[d] != nil {
		return
	}
	p := &light2DPreview{isCaster: d.Gen.RegisterKey == light2d.OccluderBindingKey()}
	r[d] = p
	if !p.isCaster {
		m.AttachMarker(e, markers.Light)
	}
	r.Update(h, e, d)
	p.remove = h.Lights2D().Attach(e.StageData.Description.Id, p.isCaster, func() (rendering.Light2D, bool) { return p.read(e) })
	p.destroy = e.OnDestroy.Add(func() {
		// Removing a callback while its event is iterating invalidates the
		// remaining indices. Entity cleanup already clears the event.
		p.destroy = 0
		r.Detatched(h, m, e, d)
	})
}
func (r light2DRenderer) Detatched(_ *engine.Host, m *editor_stage_manager.StageManager, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	if p := r[d]; p != nil {
		p.remove()
		if p.destroy != 0 {
			e.OnDestroy.Remove(p.destroy)
		}
		if !p.isCaster {
			m.DetachMarker(e, markers.Light)
		}
		delete(r, d)
	}
}
func (r light2DRenderer) Update(_ *engine.Host, e *editor_stage_manager.StageEntity, d *entity_data_binding.EntityDataEntry) {
	p := r[d]
	if p == nil {
		return
	}
	p.ready = false
	if p.isCaster {
		tileSettings(e, light2d.OccluderBindingKey(), &p.caster)
	} else {
		tileSettings(e, light2d.BindingKey(), &p.light)
	}
}
func (light2DRenderer) Show(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (light2DRenderer) Hide(*engine.Host, *editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
}
