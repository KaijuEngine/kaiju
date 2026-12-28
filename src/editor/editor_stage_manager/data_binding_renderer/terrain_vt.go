// Copyright (c) 2015-present Brent Farris. MIT License.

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
)

type terrainRenderer struct {
	previews map[*entity_data_binding.EntityDataEntry]*terrainPreview
	waiting  map[*terrainPreview]bool
}

type terrainPreview struct {
	host                                   *engine.Host
	entity                                 *stage.StageEntity
	config                                 material.TerrainVT
	detach                                 func()
	activate, deactivate, surface, destroy events.Id
}

func init() {
	AddRenderer(material.TerrainVTKey(), &terrainRenderer{
		previews: make(map[*entity_data_binding.EntityDataEntry]*terrainPreview),
		waiting:  make(map[*terrainPreview]bool),
	})
}

func readTerrainVT(entry *entity_data_binding.EntityDataEntry) material.TerrainVT {
	var c material.TerrainVT
	c.Asset, _ = entry.FieldValueByName("Asset").(content_id.RVT)
	c.WriterAsset2, _ = entry.FieldValueByName("WriterAsset2").(content_id.RVT)
	c.WriterAsset3, _ = entry.FieldValueByName("WriterAsset3").(content_id.RVT)
	c.WriterAsset4, _ = entry.FieldValueByName("WriterAsset4").(content_id.RVT)
	c.GeneratedSource, _ = entry.FieldValueByName("GeneratedSource").(string)
	c.Volume, _ = entry.FieldValueByName("Volume").(string)
	c.Minimum, _ = entry.FieldValueByName("Minimum").(matrix.Vec3)
	c.Maximum, _ = entry.FieldValueByName("Maximum").(matrix.Vec3)
	c.Enabled, _ = entry.FieldValueByName("Enabled").(bool)
	c.Writer, _ = entry.FieldValueByName("Writer").(bool)
	c.MainPass, _ = entry.FieldValueByName("MainPass").(string)
	c.SortPriority, _ = entry.FieldValueByName("SortPriority").(int)
	c.SkipMips, _ = entry.FieldValueByName("SkipMips").(int)
	c.MinCoverage, _ = entry.FieldValueByName("MinCoverage").(int)
	c.Receiver, _ = entry.FieldValueByName("Receiver").(bool)
	return c
}

func (r *terrainRenderer) Attached(h *engine.Host, _ *stage.StageManager, e *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	if r.previews[entry] != nil {
		return
	}
	p := &terrainPreview{host: h, entity: e, config: readTerrainVT(entry)}
	r.previews[entry] = p
	p.activate = e.OnActivate.Add(func() { r.start(p) })
	p.deactivate = e.OnDeactivate.Add(func() { r.stop(p) })
	p.surface = e.OnSurfaceChanged.Add(func() {
		r.stop(p)
		r.start(p)
	})
	p.destroy = e.OnDestroy.Add(func() {
		// AttachTerrainVT has its own destroy handler. Do not modify the
		// OnDestroy callback list while the engine is iterating it.
		delete(r.previews, entry)
		delete(r.waiting, p)
		e.OnSurfaceChanged.Remove(p.surface)
	})
	r.start(p)
}

func (r *terrainRenderer) Detatched(_ *engine.Host, _ *stage.StageManager, e *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	if p := r.previews[entry]; p != nil {
		delete(r.previews, entry)
		e.OnActivate.Remove(p.activate)
		e.OnDeactivate.Remove(p.deactivate)
		e.OnDestroy.Remove(p.destroy)
		e.OnSurfaceChanged.Remove(p.surface)
		r.stop(p)
	}
}

func (*terrainRenderer) Show(*engine.Host, *stage.StageEntity, *entity_data_binding.EntityDataEntry) {
}
func (*terrainRenderer) Hide(*engine.Host, *stage.StageEntity, *entity_data_binding.EntityDataEntry) {
}

func (r *terrainRenderer) Update(_ *engine.Host, _ *stage.StageEntity, entry *entity_data_binding.EntityDataEntry) {
	p := r.previews[entry]
	if p == nil {
		return
	}
	config := readTerrainVT(entry)
	// The runtime tracks world transforms, including parent movement. Keep
	// the decoded writer mesh and resident pages during gizmo drags.
	if config != p.config {
		r.stop(p)
		p.config = config
		r.start(p)
	}
}

func (r *terrainRenderer) stop(p *terrainPreview) {
	delete(r.waiting, p)
	if p.detach == nil {
		return
	}
	p.detach()
	p.detach = nil
	// The inspector changes the volume bounds one mesh at a time. A
	// previously rejected participant can join when the last old user leaves.
	for other := range r.waiting {
		if other.host == p.host && other.config.Asset == p.config.Asset && other.config.Volume == p.config.Volume {
			r.start(other)
		}
	}
}

func (r *terrainRenderer) start(p *terrainPreview) {
	e, c := p.entity, p.config
	if p.detach != nil || !c.Enabled || !e.IsActive() || e.IsDestroyed() || e.StageData.Mesh == nil {
		return
	}
	// Runtime setup consumes these records synchronously. The editor owns
	// the drawing and can replace either asset independently of the entity.
	mat := e.TerrainSource()
	if c.Receiver {
		mat = e.TerrainReceiver()
		if mat == nil {
			return
		}
	}
	if c.Writer {
		mesh := e.StageData.Description.Mesh
		e.AddNamedData(engine.TextureWriterMeshKey, mesh)
		defer e.RemoveNamedData(engine.TextureWriterMeshKey, mesh)
	}
	detach, err := material.AttachTerrainVTDraw(p.host, &e.Entity, c, mat, e.StageData.ShaderData)
	if err != nil {
		if !r.waiting[p] {
			slog.Warn("Stage terrain texture preview", "entity", e.Name(), "error", err)
		}
		r.waiting[p] = true
		return
	}
	delete(r.waiting, p)
	p.detach = detach
}
