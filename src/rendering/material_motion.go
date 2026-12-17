package rendering

import (
	"fmt"
	"reflect"
	"slices"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/spirv"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// Generated companions use the same parameter slots even when optimization
// removes a different subset of inputs from each stage.
func (d *MaterialData) motionProgram(surface ShaderData) (ShaderData, error) {
	m, err := d.Program.Motion.bind(false)
	if err != nil {
		return ShaderData{}, err
	}
	if m.Name != surface.Name+"/motion" || !reflect.DeepEqual(surface.InstanceLayout, m.InstanceLayout) ||
		!sameParameterSlots(surface.Properties, m.Properties) || !slices.Equal(surface.SamplerLabels, m.SamplerLabels) {
		return ShaderData{}, fmt.Errorf("%s: incompatible motion program", surface.Name)
	}
	data, src := m.Compile(), surface.Compile()
	return m, data.validateMotionShader(src.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler))
}

// Only mesh attributes are bound. Both instance records, any palettes and
// the prior camera are supplied through the binding 4 word stream.
func (s *ShaderDataCompiled) validateMotionShader(textures int) error {
	if s.LayoutVersion != ShaderLayoutVersion || s.Vertex == "" || s.Fragment == "" ||
		s.Geometry != "" || s.TessellationControl != "" || s.TessellationEvaluation != "" || len(s.LayoutGroups) != 2 {
		return fmt.Errorf("%s: expected a reflected vertex and fragment motion shader", s.Name)
	}
	var globals, poses, color bool
	for _, g := range s.LayoutGroups {
		if g.PushConstant != nil {
			return fmt.Errorf("%s: motion programs cannot use push constants", s.Name)
		}
		for _, l := range g.Layouts {
			if g.Type == "Vertex" && l.Source == "in" && l.Location+defTypes[l.Type].repeat*max(1, l.Count) > baseVertexAttributeCount {
				return fmt.Errorf("%s: motion programs cannot bind instance attributes", s.Name)
			}
			if g.Type == "Fragment" && l.Source == "out" && l.Location == 0 && l.Type == "vec4" {
				color = true
			}
			switch {
			case l.Binding < 0:
			case l.Binding == 0 && l.Kind == spirv.UniformBuffer:
				globals = globals || g.Type == "Vertex"
			case l.Binding == 1 && l.Kind == spirv.CombinedImageSampler && l.Count <= textures:
			case l.Binding == jointBinding && g.Type == "Vertex" && l.Kind == spirv.StorageBuffer && l.NonWritable && isJointBlock(l.Block):
				poses = true
			default:
				return fmt.Errorf("%s: incompatible motion binding %d", s.Name, l.Binding)
			}
		}
	}
	if !globals || !poses || !color {
		return fmt.Errorf("%s: expected global binding 0, readonly uvec4 stream at binding 4 and vec4 motion output", s.Name)
	}
	return nil
}

func (d *MaterialData) compileNativeMotion(db assets.Database, device *GPUDevice) (*Material, error) {
	var surface, motion ShaderData
	if err := unmarshallJsonFile(db, d.Shader, &surface); err != nil {
		return nil, err
	}
	if err := unmarshallJsonFile(db, d.MotionShader, &motion); err != nil {
		return nil, err
	}
	if surface.Name == motion.Name || surface.LayoutVersion != ShaderLayoutVersion || surface.InstanceLayout == nil ||
		len(surface.InstanceLayout.Attributes) < 4 || surface.GeometrySpv != "" || surface.TessellationControlSpv != "" || surface.TessellationEvaluationSpv != "" {
		return nil, fmt.Errorf("%s: expected a distinct model-first motion source", surface.Name)
	}
	for i, a := range surface.InstanceLayout.Attributes {
		if a.Location != uint32(i+baseVertexAttributeCount) || defTypes[a.Type].size > 16 {
			return nil, fmt.Errorf("%s: motion parameters require consecutive scalar or vector attributes", surface.Name)
		}
	}
	data, src := motion.Compile(), surface.Compile()
	if err := data.validateInterface(); err != nil {
		return nil, err
	}
	if err := data.validateMotionShader(src.DescriptorCount(1, vc.DescriptorTypeCombinedImageSampler)); err != nil {
		return nil, err
	}
	root, err := d.CompileShader(db, device, surface, true)
	if err != nil {
		return nil, err
	}
	// Native modules can depend on any of these inputs without graph metadata.
	if err := root.compileMotion(db, device, motion, true, true, true); err != nil {
		return nil, err
	}
	return root, nil
}

func (m *Material) compileMotion(db assets.Database, device *GPUDevice, sd ShaderData, time, view, light bool) error {
	if m.renderPass.construction.Name != "opaque" || !m.pipelineInfo.DepthStencil.DepthWriteEnable {
		return fmt.Errorf("%s: motion requires an opaque depth-writing surface", sd.Name)
	}
	pass := MaterialData{RenderPass: "rigid_motion.renderpass", ShaderPipeline: "rigid_motion.shaderpipeline"}
	v, err := pass.CompileShader(db, device, sd, true)
	if err != nil {
		return err
	}
	v.Id, v.motionTime, v.motionView, v.motionLight = sd.Name, time, view, light
	m.motionVariant = v
	return nil
}
