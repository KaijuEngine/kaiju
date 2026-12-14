package shader_designer

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/spirv"
)

type shaderForm struct {
	common_workspace.DataUISection
	Properties    []rendering.ShaderProperty
	SamplerLabels []string
	Stages        []shaderStageInfo
	Live          bool
}

type shaderStageInfo struct {
	Stage string
	Rows  []string
}

// Only set 0, binding 1 supplies material textures. Keep authored labels
// when a variant drops a sampler, and bound the number of new UI controls
// independently of the size of a descriptor array in an imported asset.
func textureLabels(s *rendering.ShaderData) []string {
	labels := slices.Clone(s.SamplerLabels)
	for _, group := range s.LayoutGroups {
		if group.Type == "Compute" {
			continue
		}
		for _, l := range group.Layouts {
			if l.Set != 0 || l.Binding != 1 || l.Kind != spirv.CombinedImageSampler {
				continue
			}
			for len(labels) < min(l.Count, rendering.MaxMaterialTextures) {
				labels = append(labels, fmt.Sprintf("Texture %d", len(labels)))
			}
		}
	}
	return labels
}

func (win *ShaderDesigner) shaderForm() shaderForm {
	s := &win.shader.ShaderData
	options := collectFileOptions(win.ed.ProjectFileSystem())
	for stage := range options {
		// Blank stages must remain selectable, even with one source file.
		options[stage] = append(options[stage], ui.SelectOption{Name: "- None -"})
	}
	form := shaderForm{
		DataUISection: common_workspace.ReflectUIStructure(win.ed.Cache(), s, "", options),
		Properties:    s.Properties, Live: win.liveShader != nil,
		SamplerLabels: textureLabels(s),
	}
	form.Name = "Shader Editor"
	// Compiled asset IDs are managed by the publisher. Sampler labels are
	// strings indexed by texture slot, not the generic form's bitmask field.
	form.Fields = slices.DeleteFunc(form.Fields, func(f common_workspace.DataUISectionField) bool {
		return strings.HasSuffix(f.Name, "Spv") || f.Name == "SamplerLabels"
	})
	for _, group := range s.LayoutGroups {
		stage := shaderStageInfo{Stage: group.Type}
		if group.Type == "Compute" {
			stage.Rows = append(stage.Rows, fmt.Sprintf("Workgroup %d × %d × %d", group.WorkGroups[0], group.WorkGroups[1], group.WorkGroups[2]))
		}
		if pc := group.PushConstant; pc != nil {
			stage.Rows = append(stage.Rows, fmt.Sprintf("Push constants [%d, %d) bytes", pc.Start, pc.End))
		}
		for _, l := range group.Layouts {
			typ := l.Type
			if l.Count > 1 {
				typ += fmt.Sprintf("[%d]", l.Count)
			}
			var row string
			if l.Binding >= 0 {
				row = fmt.Sprintf("Set %d · Binding %d · %s", max(l.Set, 0), l.Binding, typ)
				if l.Block != nil {
					row += fmt.Sprintf(" · %d bytes", l.Block.End)
					if stride := l.Block.RuntimeStride; stride != 0 {
						row += fmt.Sprintf(" + %d per element", stride)
					}
				}
				if l.InputAttachment >= 0 {
					row += fmt.Sprintf(" · Attachment %d", l.InputAttachment)
				}
			} else {
				row = fmt.Sprintf("%s %d · %s", l.Source, l.Location, typ)
			}
			if l.Name != "" {
				row += " · " + l.Name
			}
			if group.Type == "Vertex" && l.Source == "in" && l.Location >= 12 &&
				!slices.ContainsFunc(s.Properties, func(p rendering.ShaderProperty) bool { return int(p.Location) == l.Location && p.Active }) {
				if s.DrawInstanceData != "" {
					row += " · Provided by " + s.DrawInstanceData
				} else if len(l.Dimensions) > 0 || strings.HasPrefix(l.Type, "mat") || strings.HasPrefix(l.Type, "ivec") || strings.HasPrefix(l.Type, "uvec") {
					row += " · Unsupported property shape"
				} else {
					row += " · Managed by the draw type"
				}
			}
			stage.Rows = append(stage.Rows, row)
		}
		form.Stages = append(form.Stages, stage)
	}
	return form
}

// Read a complete draft instead of committing partial numeric input on
// each keypress. A failed compile leaves both the saved defaults and the
// text in the controls intact, including a temporarily invalid value.
func (win *ShaderDesigner) readShaderProperties(next *rendering.ShaderData) error {
	doc := win.shaderDoc
	next.Properties = slices.Clone(next.Properties)
	for i := range next.Properties {
		p := &next.Properties[i]
		prefix := "property-" + p.ID + "-"
		label, ok := doc.GetElementById(prefix + "label")
		visible, found := doc.GetElementById(prefix + "visible")
		if !ok || !found {
			return fmt.Errorf("missing controls for %s", p.ID)
		}
		p.Label = strings.TrimSpace(label.UI.ToInput().Text())
		p.Visible = visible.UI.ToCheckbox().IsChecked()
		if color, ok := doc.GetElementById(prefix + "color"); ok {
			p.Color = color.UI.ToCheckbox().IsChecked()
		}
		p.Default = make([]float64, len(p.Default))
		for j := range p.Default {
			field, ok := doc.GetElementById(prefix + "default-" + strconv.Itoa(j))
			if !ok {
				return fmt.Errorf("missing default for %s", p.ID)
			}
			value, err := strconv.ParseFloat(strings.TrimSpace(field.UI.ToInput().Text()), 64)
			if err != nil {
				return fmt.Errorf("%s (%s) needs a numeric default in field %d", p.Label, p.ID, j+1)
			}
			p.Default[j] = value
		}
	}
	next.SamplerLabels = textureLabels(next)
	for i := range next.SamplerLabels {
		if label, ok := doc.GetElementById("sampler-label-" + strconv.Itoa(i)); ok {
			next.SamplerLabels[i] = label.UI.ToInput().Text()
		}
	}
	return nil
}
