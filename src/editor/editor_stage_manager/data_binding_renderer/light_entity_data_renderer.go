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
	"kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func init() {
	AddRenderer(engine_entity_data_light.BindingKey(), &LightEntityDataRenderer{
		Lights: make(map[*editor_stage_manager.StageEntity]lightEntityDataDrawing),
	})
}

type LightEntityDataRenderer struct {
	Lights map[*editor_stage_manager.StageEntity]lightEntityDataDrawing
}

type lightEntityDataDrawing struct {
	lines rendering.DrawInstance
	light *lighting.LightEntry
}

func (c *LightEntityDataRenderer) Attached(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("LightEntityDataRenderer.Attached").End()
	if _, ok := c.Lights[target]; ok {
		return
	}
	manager.AttachMarker(target, markers.Light)
	normalizeLegacyLightColors(data)
	lightType := bindingLightType(data)
	l := rendering.NewLight(host.Window.GpuInstance.PrimaryDevice(),
		host.AssetDatabase(), host.MaterialCache(), lightType)
	l.SetPosition(target.Transform.WorldPosition())
	l.SetDirection(target.Transform.Up().Negative())
	l.SetAmbient(data.FieldValueByName("Ambient").(matrix.Vec3))
	l.SetDiffuse(data.FieldValueByName("Diffuse").(matrix.Vec3))
	l.SetSpecular(data.FieldValueByName("Specular").(matrix.Vec3))
	l.SetIntensity(float32(data.FieldValueByName("Intensity").(float32)))
	l.SetConstant(float32(data.FieldValueByName("Constant").(float32)))
	l.SetLinear(float32(data.FieldValueByName("Linear").(float32)))
	l.SetQuadratic(float32(data.FieldValueByName("Quadratic").(float32)))
	l.SetCutoff(float32(data.FieldValueByName("Cutoff").(float32)))
	l.SetOuterCutoff(float32(data.FieldValueByName("OuterCutoff").(float32)))
	l.SetCastsShadows(data.FieldValueByName("CastsShadows").(bool))
	lines := c.createLines(host, &target.Transform)
	lines.Deactivate()
	c.Lights[target] = lightEntityDataDrawing{
		lines: lines,
		light: host.Lighting().Lights.Add(&target.Transform, l),
	}
	target.OnActivate.Add(func() {
		if d, ok := c.Lights[target]; ok {
			d.light = host.Lighting().Lights.Add(&target.Transform, l)
			c.Lights[target] = d
		}
	})
	target.OnDeactivate.Add(func() {
		if d, ok := c.Lights[target]; ok {
			host.Lighting().Lights.Remove(d.light)
			d.light = nil
			c.Lights[target] = d
		}
	})
	target.OnDestroy.Add(func() {
		c.Detatched(host, manager, target, data)
	})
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
		if d.light != nil {
			host.Lighting().Lights.Remove(d.light)
		}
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
	l.light.Light.SetPosition(l.light.Transform.WorldPosition())
	l.light.Light.SetDirection(l.light.Transform.Up().Negative())
	l.light.Light.SetAmbient(data.FieldValueByName("Ambient").(matrix.Vec3))
	l.light.Light.SetDiffuse(data.FieldValueByName("Diffuse").(matrix.Vec3))
	l.light.Light.SetSpecular(data.FieldValueByName("Specular").(matrix.Vec3))
	l.light.Light.SetIntensity(float32(data.FieldValueByName("Intensity").(float32)))
	l.light.Light.SetConstant(float32(data.FieldValueByName("Constant").(float32)))
	l.light.Light.SetLinear(float32(data.FieldValueByName("Linear").(float32)))
	l.light.Light.SetQuadratic(float32(data.FieldValueByName("Quadratic").(float32)))
	l.light.Light.SetCutoff(float32(data.FieldValueByName("Cutoff").(float32)))
	l.light.Light.SetOuterCutoff(float32(data.FieldValueByName("OuterCutoff").(float32)))
	l.light.Light.SetCastsShadows(data.FieldValueByName("CastsShadows").(bool))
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
