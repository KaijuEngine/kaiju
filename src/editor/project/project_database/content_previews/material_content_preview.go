/******************************************************************************/
/* material_content_preview.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_previews

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func (p *ContentPreviewer) updateSphereTransform() *matrix.Transform {
	host := p.ed.Host()
	cam := host.PrimaryCamera()
	ratio := cam.Width() / cam.Height()
	scaleOut := max(sphereRadius, ratio, 1/ratio) + 1.5
	spherePos := cam.Position().Add(cam.Forward().Scale(scaleOut))
	p.sphereTransform.SetPosition(spherePos)
	p.sphereTransform.SetScale(matrix.NewVec3(ratio, 1, ratio))
	p.sphereTransform.SetRotation(p.rotForMaterialTransform())
	return &p.sphereTransform
}

func (p *ContentPreviewer) renderMaterial(id string) {
	mat, err := readMaterial(id, p.ed)
	if err != nil {
		slog.Error("failed to generate a preview for material", "id", id, "error", err)
		p.completeProc()
		return
	}
	// A Camera Effect has a full-frame preview in Material Studio only.
	if mat == nil {
		p.completeProc()
		return
	}
	host := p.ed.Host()
	mesh := rendering.NewMeshSphere(host.MeshCache(), sphereRadius, sphereSegments, sphereSegments)
	sd := shader_data_registry.CreateForShader(mat.Shader)
	if sd == nil {
		p.completeProc()
		return
	}
	draw := rendering.Drawing{
		Material:   mat,
		Mesh:       mesh,
		ShaderData: sd,
		Transform:  p.updateSphereTransform(),
		ViewCuller: &host.Cameras.Primary,
	}
	host.Drawings.AddDrawing(draw)
	host.RunBeforeRender(func() {
		mat.Shader.DelayedCreate(host.Window.GpuInstance.PrimaryDevice(), host.AssetDatabase())
		p.readRenderPassAfterNextRender(host, id, sd)
	})
}

func (p *ContentPreviewer) rotForMaterialTransform() matrix.Vec3 {
	view := matrix.Mat4LookAt(p.sphereTransform.Position(),
		p.cam.Position(), matrix.Vec3Up())
	rot := matrix.Mat4Identity()
	rot[matrix.Mat4x0y0] = view[matrix.Mat4x0y0]
	rot[matrix.Mat4x0y1] = view[matrix.Mat4x1y0]
	rot[matrix.Mat4x0y2] = view[matrix.Mat4x2y0]
	rot[matrix.Mat4x1y0] = view[matrix.Mat4x0y1]
	rot[matrix.Mat4x1y1] = view[matrix.Mat4x1y1]
	rot[matrix.Mat4x1y2] = view[matrix.Mat4x2y1]
	rot[matrix.Mat4x2y0] = view[matrix.Mat4x0y2]
	rot[matrix.Mat4x2y1] = view[matrix.Mat4x2y1]
	rot[matrix.Mat4x2y2] = view[matrix.Mat4x2y2]
	rot[matrix.Mat4x0y2] *= -1
	rot[matrix.Mat4x1y2] *= -1
	rot[matrix.Mat4x2y2] *= -1
	q := matrix.QuaternionFromMat4(rot)
	return q.ToEuler()
}

func readMaterial(id string, ed EditorInterface) (*rendering.Material, error) {
	defer tracing.NewRegion("content_previews.readMaterial").End()
	cc, err := ed.Cache().Read(id)
	if err != nil {
		return nil, err
	}
	if cc.Config.Type != (content_database.Material{}).TypeName() {
		return nil, fmt.Errorf("can't generate a material preview image for content, the provided id '%s' is not a material", id)
	}
	matStr, err := ed.ProjectFileSystem().ReadFile(cc.ContentPath())
	if err != nil {
		return nil, err
	}
	key := "preview_" + id
	var materialData rendering.MaterialData
	if err := json.Unmarshal([]byte(matStr), &materialData); err != nil {
		slog.Error("failed to read the material", "material", key, "error", err)
		return nil, err
	}
	if materialData.Camera != nil {
		return nil, nil
	}
	materialData.RenderPass = "ed_thumb_preview_mesh.renderpass"
	materialData.ShaderPipeline = "ed_thumb_preview_mesh.shaderpipeline"
	// The thumbnail target has no opaque scene depth or temporal history.
	materialData.MotionShader = ""
	if p := materialData.Program; p != nil {
		p.Motion, p.MotionTime, p.MotionView, p.MotionLight = nil, false, false, false
	}
	host := ed.Host()
	var mat *rendering.Material
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		mat, err = materialData.CompileExt(host.AssetDatabase(), device, true)
	})
	if err != nil {
		return nil, err
	}
	mat.Id = key
	return mat, nil
}
