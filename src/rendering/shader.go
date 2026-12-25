/******************************************************************************/
/* shader.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"log/slog"
	"runtime"
	"strings"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/platform/profiler/tracing"
)

type ShaderType int

const (
	ShaderTypeGraphics ShaderType = iota
	ShaderTypeCompute
)

type Shader struct {
	frameProgram *frameProgram
	cleanup      runtime.Cleanup
	RenderId     ShaderId
	data         ShaderDataCompiled
	properties   *propertySource
	Material     MaterialData
	DriverData   ShaderDriverData
	subShaders   map[string]*Shader
	pipelineInfo *ShaderPipelineDataCompiled
	renderPass   weak.Pointer[RenderPass]
	Type         ShaderType
}

type ShaderData struct {
	// Bound only by MaterialProgram. Ordinary shader assets read stages by ID.
	modules                     *materialModules `visible:"false"`
	uniformMaps                 bool
	Name                        string
	DrawInstanceData            string `label:"Draw Instance Data"`
	EnableDebug                 bool
	Vertex                      string                `options:""`
	VertexFlags                 string                `tip:"CompileFlags"`
	Fragment                    string                `options:""`
	FragmentFlags               string                `tip:"CompileFlags"`
	Geometry                    string                `options:""`
	GeometryFlags               string                `tip:"CompileFlags"`
	TessellationControl         string                `options:""`
	TessellationControlFlags    string                `tip:"CompileFlags"`
	TessellationEvaluation      string                `options:""`
	TessellationEvaluationFlags string                `tip:"CompileFlags"`
	Compute                     string                `options:""`
	ComputeFlags                string                `tip:"CompileFlags"`
	LayoutVersion               int                   `visible:"false" json:",omitempty"`
	InstanceLayout              *ShaderInstanceLayout `visible:"false" json:",omitempty"`
	PropertyVersion             int                   `visible:"false" json:",omitempty"`
	Properties                  []ShaderProperty      `visible:"false" json:",omitempty"`
	Responses                   []Response            `visible:"false" json:",omitempty"`
	LayoutGroups                []ShaderLayoutGroup   `visible:"false"`
	SamplerLabels               []string
	VertexSpv                   string
	FragmentSpv                 string
	GeometrySpv                 string
	TessellationControlSpv      string
	TessellationEvaluationSpv   string
	ComputeSpv                  string
}

type ShaderDataCompiled struct {
	modules                *materialModules
	uniformMaps            bool
	Name                   string
	DrawInstanceData       string
	Vertex                 string
	Fragment               string
	Geometry               string
	TessellationControl    string
	TessellationEvaluation string
	Compute                string
	LayoutVersion          int
	InstanceLayout         *ShaderInstanceLayout
	PropertyVersion        int
	Properties             []ShaderProperty
	Responses              []Response
	LayoutGroups           []ShaderLayoutGroup
	drawBuffers            []ShaderLayout
	descriptors            DescriptorSetLayoutStructure
	layoutError            error
	standaloneFragment     bool
	SamplerLabels          []string
	drawInputs             []shaderDrawInput
	samplesScene           bool
	skyField               bool
	surfaceGI              bool
	surfaceGIVertex        bool
	surfaceGIAtlas         bool
	materialTexels         bool
	postField              bool
}

// Fragment input indices select the subpass's input references, independently
// of descriptor bindings and framebuffer attachment numbers.
type shaderDrawInput struct {
	index   int
	binding uint32
}

func (s *ShaderDataCompiled) IsCompute() bool { return s.Compute != "" }

func (d ShaderData) DrawInstanceDataName() string {
	return drawInstanceDataName(d.DrawInstanceData, d.Name)
}

func (sd ShaderDataCompiled) DrawInstanceDataName() string {
	return drawInstanceDataName(sd.DrawInstanceData, sd.Name)
}

func drawInstanceDataName(name, fallback string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return fallback
	}
	return name
}

func (s *ShaderDataCompiled) SelectLayout(stage string) *ShaderLayoutGroup {
	for i := range s.LayoutGroups {
		if s.LayoutGroups[i].Type == stage {
			return &s.LayoutGroups[i]
		}
	}
	return nil
}

func (sd *ShaderDataCompiled) WorkGroups() [3]uint32 {
	if !sd.IsCompute() {
		return [3]uint32{0, 0, 0}
	}
	g := sd.SelectLayout("Compute")
	if g == nil {
		return [3]uint32{}
	}
	return g.WorkGroups
}

func (sd *ShaderDataCompiled) Stride() uint32 {
	if sd.InstanceLayout != nil {
		return sd.instanceStride()
	}
	stride := uint32(0)
	if !sd.IsCompute() {
		g := sd.SelectLayout("Vertex")
		if g == nil {
			return 0
		}
		for i := range g.Layouts {
			l := &g.Layouts[i]
			if l.Source == "in" && l.Location >= 8 {
				stride += uint32(fieldSize(l.Type, l.FullName()))
			}
		}
	}
	return stride
}

func (sd *ShaderDataCompiled) ToDescriptorSetLayoutStructure() DescriptorSetLayoutStructure {
	defer tracing.NewRegion("Shader.ToDescriptorSetLayoutStructure").End()
	if sd.descriptors.Types != nil || sd.layoutError != nil {
		return sd.descriptors
	}
	structure, _ := mergeDescriptorLayouts(sd.LayoutGroups)
	return structure
}

func (d *ShaderData) Compile() ShaderDataCompiled {
	defer tracing.NewRegion("Shader.Compile").End()
	compiled := ShaderDataCompiled{
		modules:                d.modules,
		uniformMaps:            d.uniformMaps,
		Name:                   d.Name,
		DrawInstanceData:       d.DrawInstanceDataName(),
		Vertex:                 d.VertexSpv,
		Fragment:               d.FragmentSpv,
		Geometry:               d.GeometrySpv,
		Compute:                d.ComputeSpv,
		TessellationControl:    d.TessellationControlSpv,
		TessellationEvaluation: d.TessellationEvaluationSpv,
		LayoutVersion:          d.LayoutVersion,
		InstanceLayout:         d.InstanceLayout,
		PropertyVersion:        d.PropertyVersion,
		Properties:             cloneProperties(d.Properties),
		Responses:              cloneResponses(d.Responses),
		LayoutGroups:           d.LayoutGroups,
		SamplerLabels:          d.SamplerLabels,
	}
	compiled.descriptors, compiled.layoutError = mergeDescriptorLayouts(d.LayoutGroups)
	compiled.drawBuffers = compiled.DrawBuffers()
	if vertex := compiled.SelectLayout("Vertex"); vertex != nil {
		for i := range vertex.Layouts {
			if vertex.Layouts[i].isSurfaceGI() {
				compiled.surfaceGIVertex = true
			}
		}
	}
	if fragment := compiled.SelectLayout("Fragment"); fragment != nil {
		for i := range fragment.Layouts {
			l := &fragment.Layouts[i]
			if l.isSkyField() {
				compiled.skyField = true
			}
			if l.isSurfaceGI() {
				compiled.surfaceGI = true
			}
			if l.isSurfaceGIAtlas() {
				compiled.surfaceGIAtlas = true
			}
			if l.isMaterialTexels() {
				compiled.materialTexels = true
			}
			if l.isPostField() {
				compiled.postField = true
			}
			if index, ok := sceneInputIndex(*l); ok {
				compiled.samplesScene = true
				compiled.drawInputs = append(compiled.drawInputs, shaderDrawInput{index, uint32(l.Binding)})
			} else if l.Type == "subpassInput" && l.Binding >= 0 && l.Set <= 0 {
				compiled.drawInputs = append(compiled.drawInputs, shaderDrawInput{l.InputAttachment, uint32(l.Binding)})
			} else if compiled.Fragment == reducedFragment && l.Set <= 0 && l.Binding == 2 && l.Type == "sampler2D" {
				// The first input reference is sampled in full-resolution
				// coordinates. GLSL samplers have no input_attachment_index.
				compiled.drawInputs = append(compiled.drawInputs, shaderDrawInput{0, uint32(l.Binding)})
			}
		}
	}
	return compiled
}

func (s *Shader) ShaderDataName() string { return s.data.Name }

func (s *Shader) DrawInstanceDataName() string { return s.data.DrawInstanceDataName() }

func (s *Shader) AddSubShader(key string, shader *Shader) {
	shader.pipelineInfo = s.pipelineInfo
	shader.renderPass = s.renderPass
	s.subShaders[key] = shader
}

func (s *Shader) RemoveSubShader(key string) {
	delete(s.subShaders, key)
}

func (s *Shader) SubShader(key string) *Shader {
	return s.subShaders[key]
}

func NewShader(shaderData ShaderDataCompiled) *Shader {
	s := &Shader{
		data:       shaderData,
		subShaders: make(map[string]*Shader),
		DriverData: NewShaderDriverData(),
		Type:       ShaderTypeGraphics,
	}
	if shaderData.Compute != "" {
		s.Type = ShaderTypeCompute
	}
	s.publishProperties()
	return s
}

func (s *Shader) Reload(shaderData ShaderDataCompiled) {
	s.reload(shaderData)
	s.publishProperties()
}

func (s *Shader) reload(shaderData ShaderDataCompiled) {
	s.frameProgram = nil
	s.RenderId = ShaderId{}
	s.data = shaderData
	s.Type = ShaderTypeGraphics
	if shaderData.IsCompute() {
		s.Type = ShaderTypeCompute
	}
	s.DriverData = NewShaderDriverData()
}

func (s *Shader) DelayedCreate(device *GPUDevice, assetDatabase assets.Database) {
	if err := device.CreateShader(s, assetDatabase); err != nil {
		slog.Error("Shader creation failed", "shader", s.data.Name, "error", err)
		return
	}
	for _, ss := range s.subShaders {
		device.CreateShader(ss, assetDatabase)
	}
}
