/******************************************************************************/
/* camera_data_binding_renderer.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package data_binding_renderer

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

const (
	translationGizmoShaftHeight = 1.5
	translationGizmoShaftRadius = 0.025
	translationGizmoArrowHeight = 0.35
	translationGizmoArrowRadius = 0.175
)

func init() {
	AddRenderer(engine_entity_data_camera.BindingKey(), &CameraEntityDataRenderer{
		Frustums: make(map[*editor_stage_manager.StageEntity]cameraDataBindingDrawing),
	})
}

type CameraEntityDataRenderer struct {
	Frustums map[*editor_stage_manager.StageEntity]cameraDataBindingDrawing
}

type cameraDataBindingDrawing struct {
	manager *editor_stage_manager.StageManager
	key     string
	sd      rendering.DrawInstance
	arrowSd rendering.DrawInstance
}

func (c *CameraEntityDataRenderer) Attached(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("CameraEntityDataRenderer.Attached").End()
	if _, ok := c.Frustums[target]; ok {
		slog.Error("there is an internal error in state for the editor's CameraEntityDataRenderer, show was called before any hide happened. Double selected the same target?")
		c.Detatched(host, manager, target, data)
	}

	cam := frustumCamera(host, manager, target, data)
	identity := matrix.Mat4Identity()
	identity.Rotate(matrix.NewVec3(-90, 0, 0))

	//* key name generation log needs to be confirmed
	m := rendering.NewMeshArrowWithTransform(host.MeshCache(),
		translationGizmoShaftHeight, translationGizmoShaftRadius,
		translationGizmoArrowHeight, translationGizmoArrowRadius, 10, identity, fmt.Sprintf("%s", target.Name()))

	mat, _ := host.MaterialCache().Material("gizmo_overlay.material")
	arrowSd := shader_data_registry.Create("unlit").(*shader_data_registry.ShaderDataUnlit)
	arrowSd.Color = matrix.ColorCadetBlue()

	host.Drawings.AddDrawing(rendering.Drawing{
		Material:   mat,
		Mesh:       m,
		ShaderData: arrowSd,
		Transform:  &target.Transform,
		Layer:      rendering.RenderLayerEditor,
		ViewCuller: &host.Cameras.Primary,
	})
	arrowSd.Deactivate()

	frustum := rendering.NewMeshFrustumBox(host.MeshCache(), cam.InverseProjection())
	material, err := host.MaterialCache().Material(assets.MaterialDefinitionEdFrustumWire)
	if err != nil {
		slog.Error("failed to load transform wire material", "error", err)
		return
	}
	sd := shader_data_registry.Create(material.Shader.DrawInstanceDataName())
	sd.(*shader_data_registry.ShaderDataEdFrustumWire).Color = matrix.ColorWhite()
	sd.(*shader_data_registry.ShaderDataEdFrustumWire).FrustumProjection = cam.InverseProjection()
	host.Drawings.AddDrawing(rendering.Drawing{
		Material:   material,
		Mesh:       frustum,
		ShaderData: sd,
		Transform:  &target.Transform,
		Layer:      rendering.RenderLayerEditor,
		ViewCuller: &host.Cameras.Primary,
	})
	sd.Deactivate()
	manager.AttachMarker(target, markers.Camera)
	c.Frustums[target] = cameraDataBindingDrawing{manager, frustum.Key(), sd, arrowSd}
	target.OnActivate.Add(func() {
		if d, ok := c.Frustums[target]; ok {
			d.sd.Activate()
			d.arrowSd.Activate()
		}
	})
	target.OnDeactivate.Add(func() {
		if d, ok := c.Frustums[target]; ok {
			d.arrowSd.Deactivate()
			d.sd.Deactivate()
		}
	})
	target.OnDestroy.Add(func() {
		c.Detatched(host, manager, target, data)
	})
}

func (c *CameraEntityDataRenderer) Detatched(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("CameraEntityDataRenderer.Detatched").End()
	if d, ok := c.Frustums[target]; ok {
		d.sd.Destroy()
		manager.DetachMarker(target, markers.Camera)
		d.arrowSd.Destroy()
		host.MeshCache().RemoveMesh(d.key)
		delete(c.Frustums, target)
	}
}

func (c *CameraEntityDataRenderer) Show(host *engine.Host, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("CameraEntityDataRenderer.Show").End()
	if d, ok := c.Frustums[target]; ok {
		c.Update(host, target, data)
		d.sd.Activate()
		d.arrowSd.Activate()
	}
}

func (c *CameraEntityDataRenderer) Hide(host *engine.Host, target *editor_stage_manager.StageEntity, _ *entity_data_binding.EntityDataEntry) {
	defer tracing.NewRegion("CameraEntityDataRenderer.Hide").End()
	if d, ok := c.Frustums[target]; ok {
		d.sd.Deactivate()
		d.arrowSd.Deactivate()
	}
}

func (c *CameraEntityDataRenderer) Update(host *engine.Host, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) {
	if t, ok := c.Frustums[target]; ok {
		cam := frustumCamera(host, t.manager, target, data)
		t.sd.(*shader_data_registry.ShaderDataEdFrustumWire).FrustumProjection = cam.InverseProjection()
	}
}

func frustumCamera(host *engine.Host, manager *editor_stage_manager.StageManager, target *editor_stage_manager.StageEntity, data *entity_data_binding.EntityDataEntry) cameras.Camera {
	w, h := manager.CameraViewport[0], manager.CameraViewport[1]
	if w <= 0 || h <= 0 {
		w, h = host.Window.Width(), host.Window.Height()
	}
	c := engine_entity_data_camera.NewCameraDataBinding()
	c.Width, _ = data.FieldValueByName("Width").(float32)
	c.Height, _ = data.FieldValueByName("Height").(float32)
	c.FitViewport, _ = data.FieldValueByName("FitViewport").(bool)
	c.PixelPerfect, _ = data.FieldValueByName("PixelPerfect").(bool)
	c.ReferenceWidth, _ = data.FieldValueByName("ReferenceWidth").(int)
	c.ReferenceHeight, _ = data.FieldValueByName("ReferenceHeight").(int)
	c.PixelFraming, _ = data.FieldValueByName("PixelFraming").(string)
	c.PixelSnapping, _ = data.FieldValueByName("PixelSnapping").(string)
	typ, _ := data.FieldValueByName("Type").(int)
	c.Type = engine_entity_data_camera.CameraType(typ)
	c.FOV = data.FieldValueByName("FOV").(float32)
	c.NearPlane = data.FieldValueByName("NearPlane").(float32)
	c.FarPlane = data.FieldValueByName("FarPlane").(float32)
	if manager.CameraViewport[0] > 0 {
		return c.NewPreviewCameraForPPU(&target.Transform, float32(w), float32(h), host.PixelsPerUnit())
	}
	return c.NewCameraForPPU(&target.Transform, float32(max(1, w)), float32(max(1, h)), host.PixelsPerUnit())
}
