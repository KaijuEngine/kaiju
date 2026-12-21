package rendering

import "kaijuengine.com/rendering/gpu_enums"

// DebugOverlay creates a two-sided diagnostic variant without modifying the
// shared material. The caller keeps the returned root alive for its instances.
func (m *Material) DebugOverlay(shaders *ShaderCache, xray bool) (*Material, error) {
	root := m.SelectRoot()
	root.mutex.Lock()
	defer root.mutex.Unlock()
	info := root.currentShaderInfo()
	pipeline := root.pipelineInfo
	pipeline.Rasterization.CullMode = gpu_enums.CullModeNone
	pipeline.DepthStencil.DepthTestEnable = !xray
	pipeline.DepthStencil.DepthWriteEnable = false
	shader, err := shaders.pipelineShader(info, root.renderPass, pipeline)
	if err != nil {
		return nil, err
	}
	id := "debug-overlay:"
	if xray {
		id = "debug-xray:"
	}
	return &Material{Id: id + root.Id, shaderInfo: info, renderPass: root.renderPass, pipelineInfo: pipeline, Shader: shader}, nil
}
