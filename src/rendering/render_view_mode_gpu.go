/******************************************************************************/
/* render_view_mode_gpu.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

const renderViewWireframeShaderKey = "render-view-wireframe"

func (g *GPUDevice) materialForRenderView(view RenderViewFrame, material *Material) *Material {
	if material == nil {
		return nil
	}
	selection := ResolveRenderViewModeSelectionForMode(view.ViewMode(), material, g.PhysicalDevice.Features)
	selected := selection.Material
	if selected == nil {
		selected = material
	}
	switch selection.PipelineOverride {
	case RenderViewPipelineOverrideWireframe:
		shader := g.shaderForRenderViewPipelineOverride(selected.Shader,
			selected.pipelineInfo, selection.PipelineOverride)
		if shader != nil {
			return selected.materialWithViewModeShader(selection.Mode, shader)
		}
	}
	return selected
}

func (g *GPUDevice) shaderForRenderViewPipelineOverride(base *Shader, pipelineInfo ShaderPipelineDataCompiled, override RenderViewPipelineOverride) *Shader {
	if base == nil || !base.RenderId.IsValid() || g == nil || g.Painter.caches == nil {
		return nil
	}
	key := renderViewPipelineOverrideKey(override)
	if key == "" {
		return nil
	}
	if base.subShaders == nil {
		base.subShaders = make(map[string]*Shader)
	}
	if shader := base.SubShader(key); shader != nil {
		if shader.RenderId.IsValid() {
			return shader
		}
		base.RemoveSubShader(key)
	}
	pipelineInfo = applyRenderViewPipelineOverride(pipelineInfo, override)
	shaderData := base.data
	shaderData.Name = base.ShaderDataName() + "." + key
	shader := NewShader(shaderData)
	shader.pipelineInfo = &pipelineInfo
	shader.renderPass = base.renderPass
	if err := g.CreateShader(shader, g.Painter.caches.AssetDatabase()); err != nil {
		slog.Error("failed to create render view pipeline shader override",
			"shader", base.ShaderDataName(), "override", key, "error", err)
		return nil
	}
	base.subShaders[key] = shader
	return shader
}

func renderViewPipelineOverrideKey(override RenderViewPipelineOverride) string {
	switch override {
	case RenderViewPipelineOverrideWireframe:
		return renderViewWireframeShaderKey
	default:
		return ""
	}
}

func applyRenderViewPipelineOverride(pipeline ShaderPipelineDataCompiled, override RenderViewPipelineOverride) ShaderPipelineDataCompiled {
	switch override {
	case RenderViewPipelineOverrideWireframe:
		pipeline.Name += ".wireframe"
		pipeline.Rasterization.PolygonMode = gpu_enums.PolygonModeLine
		pipeline.Rasterization.CullMode = gpu_enums.CullModeNone
		if pipeline.Rasterization.LineWidth <= 0 {
			pipeline.Rasterization.LineWidth = 1
		}
	}
	return pipeline
}

// The debug fragment shader undoes the perspective divide with gl_FragCoord.w.
// Its input is therefore the first three rows of viewport * projection * view
// applied to a world point, with an implicit fourth coordinate of one.
func geometryRasterToWorld(view, projection matrix.Mat4, width, height matrix.Float) matrix.Mat4 {
	viewport := matrix.Mat4Identity()
	viewport[0], viewport[5] = width/2, height/2
	viewport[12], viewport[13] = width/2, height/2
	m := matrix.Mat4Multiply(matrix.Mat4Multiply(view, projection), viewport)
	m[3], m[7], m[11], m[15] = 0, 0, 0, 1
	m.Inverse()
	return m
}

const (
	geometryColorBytes  = 16
	geometryMatrixBytes = 64
)

// Keep the original vertex program, descriptors and instance stride. Only
// the fragment stage is replaced, so debug colors never mutate materials.
func (g *GPUDevice) geometryDebugShader(base *Shader) *Shader {
	const key = "virtual_geometry.frag.spv"
	if base.pipelineInfo == nil || (base.pipelineInfo.PushConstant.Size != 0 && !base.data.uniformMaps) || g.Painter.caches == nil {
		return nil
	}
	if shader := base.SubShader(key); shader != nil && shader.RenderId.IsValid() {
		return shader
	}
	data := base.data
	data.Name += ".geometry"
	data.Fragment = key
	// This engine-owned debug module uses a subset of the base pipeline's
	// bindings. It is built independently of the material's fragment stage.
	data.standaloneFragment = true
	data.uniformMaps = false
	pipeline := *base.pipelineInfo
	pipeline.PushConstant = ShaderPipelinePushConstantCompiled{Size: geometryColorBytes + geometryMatrixBytes, StageFlags: gpu_enums.ShaderStageFragmentBit}
	shader := NewShader(data)
	shader.pipelineInfo = &pipeline
	shader.renderPass = base.renderPass
	if err := g.CreateShader(shader, g.Painter.caches.AssetDatabase()); err != nil {
		return nil
	}
	base.subShaders[key] = shader
	return shader
}
