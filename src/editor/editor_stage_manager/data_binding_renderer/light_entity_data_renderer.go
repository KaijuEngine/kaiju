/******************************************************************************/
/* light_data_binding_renderer.go                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package data_binding_renderer

import (
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/lighting"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() {
	AddRenderer(engine_entity_data_light.BindingKey(), &LightEntityDataRenderer{
		Lights: make(map[*editor_stage_manager.StageEntity]*lightEntityDataDrawing),
	})
}

type LightEntityDataRenderer struct {
	Lights map[*editor_stage_manager.StageEntity]*lightEntityDataDrawing
}

type lightEntityDataDrawing struct {
	lines                         rendering.DrawInstance
	light                         *lighting.LightEntry
	activate, deactivate, destroy events.Id
}

func (d *lightEntityDataDrawing) removeLight(host *engine.Host) {
	if d.light != nil {
		host.Lighting().Lights.Remove(d.light)
		d.light = nil
	}
}

func (c *LightEntityDataRenderer) Attached(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("LightEntityDataRenderer.Attached").End()
	if _, ok := c.Lights[target]; ok {
		return
	}
	manager.AttachMarker(target, markers.Light)
	normalizeLegacyLightColors(data)
	d := &lightEntityDataDrawing{lines: c.createLines(host, &target.Transform)}
	d.lines.Deactivate()
	c.Lights[target] = d
	activate := func() {
		if d.light != nil {
			return
		}
		l := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(),
			host.AssetDatabase(), host.MaterialCache(), bindingLightType(data))
		d.light = host.Lighting().Lights.Add(&target.Transform, l)
		c.Update(host, target, data)
	}
	d.activate = target.OnActivate.Add(activate)
	d.deactivate = target.OnDeactivate.Add(func() { d.removeLight(host) })
	d.destroy = target.OnDestroy.Add(func() {
		c.release(host, manager, target)
	})
	if target.IsActive() {
		activate()
	}
}

// Reflected engine bindings retain their named enum. Generated stage
// bindings store its underlying integer.
func bindingLightType(data *entity_data_binding.EntityDataEntry) rendering.LightType {
	value := data.FieldValueByName("Type")
	if kind, ok := value.(engine_entity_data_light.LightType); ok {
		return rendering.LightType(kind)
	}
	return rendering.LightType(value.(int))
}

func normalizeLegacyLightColors(data *entity_data_binding.EntityDataEntry) {
	original := engine_entity_data_light.LightEntityData{
		Ambient:  data.FieldValueByName("Ambient").(matrix.Vec3),
		Diffuse:  data.FieldValueByName("Diffuse").(matrix.Vec3),
		Specular: data.FieldValueByName("Specular").(matrix.Vec3),
	}
	normalized := original.WithLegacyColorDefaults()
	if normalized.Ambient == original.Ambient &&
		normalized.Diffuse == original.Diffuse &&
		normalized.Specular == original.Specular {
		return
	}
	data.SetFieldByName("Ambient", normalized.Ambient)
	data.SetFieldByName("Diffuse", normalized.Diffuse)
	data.SetFieldByName("Specular", normalized.Specular)
}

func (c *LightEntityDataRenderer) Detatched(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("LightEntityDataRenderer.Detatched").End()
	if d, ok := c.Lights[target]; ok {
		// Binding replacement reuses the entity, including its event lists.
		target.OnActivate.Remove(d.activate)
		target.OnDeactivate.Remove(d.deactivate)
		target.OnDestroy.Remove(d.destroy)
		c.release(host, manager, target)
	}
}

// Entity destruction is already dispatching OnDestroy. Leave its listeners intact.
func (c *LightEntityDataRenderer) release(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity) {
	if d, ok := c.Lights[target]; ok {
		d.removeLight(host)
		manager.DetachMarker(target, markers.Light)
		d.lines.Destroy()
		delete(c.Lights, target)
	}
}

func (c *LightEntityDataRenderer) Show(host *engine.Host, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("LightEntityDataRenderer.Show").End()
	if d, ok := c.Lights[target]; ok {
		d.lines.Activate()
	}
}

func (c *LightEntityDataRenderer) Hide(host *engine.Host, target *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("LightEntityDataRenderer.Hide").End()
	if d, ok := c.Lights[target]; ok {
		d.lines.Deactivate()
	}
}

func (c *LightEntityDataRenderer) Update(host *engine.Host, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	l, ok := c.Lights[target]
	if !ok || l.light == nil {
		return
	}
	lightType := bindingLightType(data)
	if l.light.Type() != lightType {
		l.light.Light = rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(),
			host.AssetDatabase(), host.MaterialCache(), lightType)
	}
	engine_entity_data_light.ApplyPose(&l.light.Light, l.light.Transform)
	// A project can still be using an older SDK when its Stage first opens.
	// Missing optional controls have the same zero values as Automatic.
	reach, _ := data.FieldValueByName("Range").(float32)
	priority, _ := data.FieldValueByName("ShadowPriority").(float32)
	mode, _ := data.FieldValueByName("BakeMode").(string)
	engine_entity_data_light.LightEntityData{
		BakeMode:       mode,
		Ambient:        data.FieldValueByName("Ambient").(matrix.Vec3),
		Diffuse:        data.FieldValueByName("Diffuse").(matrix.Vec3),
		Specular:       data.FieldValueByName("Specular").(matrix.Vec3),
		Intensity:      data.FieldValueByName("Intensity").(float32),
		Constant:       data.FieldValueByName("Constant").(float32),
		Linear:         data.FieldValueByName("Linear").(float32),
		Quadratic:      data.FieldValueByName("Quadratic").(float32),
		Cutoff:         data.FieldValueByName("Cutoff").(float32),
		OuterCutoff:    data.FieldValueByName("OuterCutoff").(float32),
		CastsShadows:   data.FieldValueByName("CastsShadows").(bool),
		Range:          reach,
		ShadowPriority: priority,
	}.Apply(&l.light.Light)
}

func (c *LightEntityDataRenderer) createLines(host *engine.Host, transform *matrix.Transform) rendering.DrawInstance {
	material, err := host.MaterialCache().Material(assets.MaterialDefinitionEdTransformWire)
	if err != nil {
		slog.Error("failed to load the grid material", "error", err)
		return nil
	}
	points := []matrix.Vec3{
		matrix.NewVec3(0, 0, 0), // Center
		matrix.NewVec3(0, -1.5, 0),
		matrix.NewVec3(-0.2, 0, -0.2),
		matrix.NewVec3(-0.2, -1, -0.2),
		matrix.NewVec3(-0.2, 0, 0.2),
		matrix.NewVec3(-0.2, -1, 0.2),
		matrix.NewVec3(0.2, 0, -0.2),
		matrix.NewVec3(0.2, -1, -0.2),
		matrix.NewVec3(0.2, 0, 0.2),
		matrix.NewVec3(0.2, -1, 0.2),
	}
	const key = "ed_directional_light_lines"
	var grid *rendering.Mesh
	var ok bool
	if grid, ok = host.MeshCache().FindMesh(key); !ok {
		grid = rendering.NewMeshGrid(host.MeshCache(), key,
			points, matrix.Color{1, 1, 1, 1})
	}
	sd := shader_data_registry.Create(material.Shader.DrawInstanceDataName())
	gsd := sd.(*shader_data_registry.ShaderDataEdTransformWire)
	gsd.Color = matrix.NewColor(1, 1, 1, 1)
	host.Drawings.AddDrawing(rendering.Drawing{
		Material:   material,
		Mesh:       grid,
		ShaderData: gsd,
		Transform:  transform,
		Layer:      rendering.RenderLayerEditor,
		ViewCuller: &host.Cameras.Primary,
	})
	return sd
}
