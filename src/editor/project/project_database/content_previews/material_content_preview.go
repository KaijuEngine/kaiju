/******************************************************************************/
/* material_content_preview.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_previews

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/materialcook"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

const (
	thumbnailView  = "content-material"
	thumbnailLayer = rendering.RenderLayerContentPreview
)

// The preview queue serializes draws. Keep one small target and one private
// program slot, independent of Stage materials and the live Studio comparison.
func (p *ContentPreviewer) renderMaterial(raw []byte) ([]byte, error) {
	products, err := db.StreamingMaterialSettings(p.ed.ProjectFileSystem(), raw, p.ed.Cache().List())
	if err != nil {
		return nil, err
	}
	raw, _, err = materialcook.UpgradeVirtual(context.Background(), raw, products)
	if err != nil {
		return nil, err
	}
	var data rendering.MaterialData
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	host := p.ed.Host()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var view *rendering.RenderView
	var cleanup func()
	ready := make(chan error, 1)
	host.RunOnMainThread(func() {
		if ctx.Err() != nil {
			return
		}
		var err error
		view, cleanup, err = startMaterialPreview(host, data)
		ready <- err
	})
	// Frame callbacks are unordered. Retire this sample before the next
	// queued job can enable the same view or replace its shader.
	defer func() {
		retired := make(chan struct{})
		host.RunOnMainThread(func() {
			if cleanup != nil {
				cleanup()
			}
			close(retired)
		})
		select {
		case <-retired:
		case <-ctx.Done():
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	img, err := authoring.CapturePreviewView(ctx, host, 3, func() *rendering.RenderView { return view })
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, img)
	return buf.Bytes(), err
}

func materialView(host *engine.Host) (*rendering.RenderView, error) {
	if view, ok := host.RenderViews.View(thumbnailView); ok {
		return view, nil
	}
	const size = 192
	target, err := host.RenderTargets.Create(rendering.RenderTargetOptions{
		Name: thumbnailView, Depth: true, Width: size, Height: size,
	})
	if err != nil {
		return nil, err
	}
	cam := cameras.NewStandardCamera(size, size, size, size, matrix.Vec3Zero())
	cam.SetProperties(40, .05, 1000, size, size)
	cam.SetPositionAndLookAt(matrix.Vec3{0, .6, 3.35}, matrix.Vec3Zero())
	view, err := host.RenderViews.Create(rendering.RenderViewOptions{
		Name: thumbnailView, Target: target, Camera: cam, LayerMask: thumbnailLayer,
		Clear: true, Sort: -101, Lighting: authoring.StudioLighting(),
	})
	if err != nil {
		host.RenderTargets.Destroy(thumbnailView)
		return nil, err
	}
	view.SetEnabled(false)
	sky, _ := authoring.StudioEnvironment("studio", 1, 0)
	view.SetIsolatedSky(host.Window.GpuInstance.PrimaryDevice(), sky)
	view.SetShaderTime(1)
	return view, nil
}

func startMaterialPreview(host *engine.Host, data rendering.MaterialData) (*rendering.RenderView, func(), error) {
	view, err := materialView(host)
	if err != nil {
		return nil, nil, err
	}
	profile := authoring.StudioLighting()
	if data.Camera != nil {
		if err := rendering.ValidateCameraProgram(data.Camera); err != nil {
			return nil, nil, err
		}
		profile = data.Camera.PreviewProfile(profile)
	}
	if err := view.SetLighting(profile); err != nil {
		return nil, nil, err
	}
	mat, err := thumbnailMaterial(host, data)
	if err != nil {
		return nil, nil, err
	}
	sd := shader_data_registry.CreateForShader(mat.Shader)
	if sd == nil {
		return nil, nil, errors.New("invalid preview shader data")
	}
	sd.SetModel(matrix.Mat4Identity())
	if skin := sd.SkinningHeader(); skin != nil {
		skin.SetSkinPalette([]matrix.Mat4{matrix.Mat4Identity()})
	}
	// The opaque checker also gives glass and camera effects a backdrop.
	ground, err := authoring.StudioGround(host, thumbnailLayer, false)
	if err != nil {
		sd.Destroy()
		return nil, nil, err
	}
	host.Drawings.AddDrawing(rendering.Drawing{
		Material: mat, Mesh: rendering.NewMeshSphere(host.MeshCache(), 1, 64, 96),
		ShaderData: sd, Layer: thumbnailLayer, SkipShadows: true,
	})
	view.SetEnabled(true)
	return view, func() {
		view.SetEnabled(false)
		sd.Destroy()
		ground.Destroy()
	}, nil
}

func thumbnailMaterial(host *engine.Host, data rendering.MaterialData) (*rendering.Material, error) {
	cache := host.MaterialCache()
	if data.Camera != nil {
		return cache.Material(assets.MaterialDefinitionPBROpaque)
	}
	if data.RenderPass != "opaque.renderpass" && data.RenderPass != "transparent.renderpass" &&
		!(data.Program != nil && data.RenderPass == "vfx_additive.renderpass") {
		return nil, errors.New("expected a surface material")
	}
	data.MotionShader = ""
	if program := data.Program; program != nil {
		const slot = "material/content-thumbnail"
		program.Surface.Shader.Name = slot
		if program.VirtualFeedback != nil {
			program.VirtualFeedback.Shader.Name = slot
		}
		program.Shadow, program.Picking, program.Motion = nil, nil, nil
		program.MotionTime, program.MotionView, program.MotionLight = false, false, false
		data.CastsShadows = false
		if mat, ok := cache.FindMaterial(slot); ok {
			return mat, cache.ReplaceProgram(slot, data)
		}
		return cache.InstallProgram(data)
	}
	// Native materials share the device's pipeline and texture caches. Read
	// the saved definition even if Stage still has a previous version loaded.
	var mat *rendering.Material
	var err error
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		mat, err = data.Compile(host.AssetDatabase(), device)
	})
	if err == nil && mat == nil {
		return nil, errors.New("preview device unavailable")
	}
	return mat, err
}
