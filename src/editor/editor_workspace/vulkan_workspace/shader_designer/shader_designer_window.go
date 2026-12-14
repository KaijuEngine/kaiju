/******************************************************************************/
/* shader_designer_window.go                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package shader_designer

import (
	"slices"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

const (
	shaderDesignerHTML = "ui/shader_designer/shader_designer_window.html"
)

type ShaderDesignerState = int

const (
	StateNone = ShaderDesignerState(iota)
	StateShader
	StateRenderPass
	StatePipeline
	StateMaterial
)

type ShaderDesignerShader struct {
	rendering.ShaderData
	id string
}

type ShaderDesignerRenderPass struct {
	rendering.RenderPassData
	id string
}

type ShaderDesignerShaderPipeline struct {
	rendering.ShaderPipelineData
	id string
}

type ShaderDesignerMaterial struct {
	rendering.MaterialData
	id   string
	name string
}

type ShaderDesigner struct {
	host              *engine.Host
	shader            ShaderDesignerShader
	renderPass        ShaderDesignerRenderPass
	pipeline          ShaderDesignerShaderPipeline
	material          ShaderDesignerMaterial
	shaderDesignerDoc *document.Document
	shaderDoc         *document.Document
	pipelineDoc       *document.Document
	renderPassDoc     *document.Document
	materialDoc       *document.Document
	nameInputField    weak.Pointer[document.Element]
	uiMan             *ui.Manager
	ed                ShaderDesignerEditorInterface
	state             ShaderDesignerState
	liveShader        *shaderWatch
}

type flagState struct {
	List    []string
	Current []string
	Path    string
	Array   string
	Field   string
	Index   int
}

func (s *ShaderDesigner) Document() *document.Document {
	switch s.state {
	case StateShader:
		return s.shaderDoc
	case StateRenderPass:
		return s.renderPassDoc
	case StatePipeline:
		return s.pipelineDoc
	case StateMaterial:
		return s.materialDoc
	default:
		return s.shaderDesignerDoc
	}
}

func (s *ShaderDesigner) Destroy() {
	s.liveShader = nil
	if s.shaderDesignerDoc != nil {
		s.shaderDesignerDoc.Destroy()
		s.shaderDesignerDoc = nil
	}
	if s.shaderDoc != nil {
		s.shaderDoc.Destroy()
		s.shaderDoc = nil
	}
	if s.renderPassDoc != nil {
		s.renderPassDoc.Destroy()
		s.renderPassDoc = nil
	}
	if s.pipelineDoc != nil {
		s.pipelineDoc.Destroy()
		s.pipelineDoc = nil
	}
	if s.materialDoc != nil {
		s.materialDoc.Destroy()
		s.materialDoc = nil
	}
}

func (s *ShaderDesigner) Reload() {
	switch s.state {
	case StateShader:
		s.reloadShaderDoc()
		s.shaderDoc.Activate()
	case StateRenderPass:
		s.reloadRenderPassDoc()
		s.renderPassDoc.Activate()
	case StatePipeline:
		s.reloadPipelineDoc()
		s.pipelineDoc.Activate()
	case StateMaterial:
		s.reloadMaterialDoc()
		s.materialDoc.Activate()
	}
}

func (s flagState) Has(val string) bool {
	return slices.Contains(s.Current, val)
}

func (s *ShaderDesigner) Initialize(host *engine.Host, uiMan *ui.Manager, ed ShaderDesignerEditorInterface) {
	s.host = host
	s.ed = ed
	s.uiMan = uiMan
	s.Reload()
}

func (win *ShaderDesigner) ChangeWindowState(state ShaderDesignerState) {
	win.liveShader = nil
	win.state = state
	if win.shaderDoc != nil {
		win.shaderDoc.Deactivate()
	}
	if win.pipelineDoc != nil {
		win.pipelineDoc.Deactivate()
	}
	if win.renderPassDoc != nil {
		win.renderPassDoc.Deactivate()
	}
	if win.materialDoc != nil {
		win.materialDoc.Deactivate()
	}
	if win.shaderDesignerDoc != nil {
		win.shaderDesignerDoc.Deactivate()
	}
	switch state {
	case StateShader:
		win.reloadShaderDoc()
		win.shaderDoc.Activate()
	case StateRenderPass:
		win.reloadRenderPassDoc()
		win.renderPassDoc.Activate()
	case StatePipeline:
		win.reloadPipelineDoc()
		win.pipelineDoc.Activate()
	case StateMaterial:
		win.reloadMaterialDoc()
		win.materialDoc.Activate()
	}
}

func (win *ShaderDesigner) ShowShaderWindow(id string, data rendering.ShaderData) {
	win.resetDataValues()
	win.shader.id = id
	win.shader.ShaderData = data
	win.ChangeWindowState(StateShader)
}

func (win *ShaderDesigner) ShowRenderPassWindow(id string, data rendering.RenderPassData) {
	win.resetDataValues()
	win.renderPass.id = id
	win.renderPass.RenderPassData = data
	win.ChangeWindowState(StateRenderPass)
}

func (win *ShaderDesigner) ShowPipelineWindow(id string, data rendering.ShaderPipelineData) {
	win.resetDataValues()
	win.pipeline.id = id
	win.pipeline.ShaderPipelineData = data
	win.ChangeWindowState(StatePipeline)
}

func (win *ShaderDesigner) ShowMaterialWindow(id string, data rendering.MaterialData) {
	win.resetDataValues()
	win.material.id = id
	if id != "" {
		if cc, err := win.ed.Cache().Read(id); err == nil {
			win.material.name = cc.Config.Name
		}
	}
	win.material.MaterialData = data
	win.ChangeWindowState(StateMaterial)
}

func (win *ShaderDesigner) Close() {
	win.ChangeWindowState(StateNone)
}

func (win *ShaderDesigner) resetDataValues() {
	win.shader = ShaderDesignerShader{}
	win.material = ShaderDesignerMaterial{}
	win.renderPass = ShaderDesignerRenderPass{}
	win.pipeline = ShaderDesignerShaderPipeline{}
}
