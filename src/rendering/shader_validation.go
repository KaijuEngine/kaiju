package rendering

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/rendering/spirv"
)

// The editor and Vulkan creation path can have the compiled target only.
func (sd *ShaderDataCompiled) validateTarget(p *ShaderPipelineDataCompiled, r *RenderPass) error {
	if sd.LayoutVersion == 0 || p == nil {
		return nil
	}
	if err := sd.validatePush(p.PushConstant.Size, uint32(p.PushConstant.StageFlags)); err != nil {
		return err
	}
	if sd.IsCompute() || r == nil {
		return nil
	}
	if sd.samplesScene {
		if (r.construction.Name != "transparent" && r.construction.Name != "studio-probe") || p.GraphicsPipeline.Subpass != 0 {
			return fmt.Errorf("%s: scene sampling requires the transparent accumulation pass", sd.Name)
		}
		// The transparent pipeline can precede the opaque framebuffer.
		// Check the live views when descriptors are written, after rebuild.
	}
	index := p.GraphicsPipeline.Subpass
	if index >= uint32(len(r.construction.SubpassDescriptions)) {
		return fmt.Errorf("%s: no subpass %d in %s", sd.Name, index, r.construction.Name)
	}
	sub := &r.construction.SubpassDescriptions[index]
	formats := make([]string, len(sub.ColorAttachmentReferences))
	for i, ref := range sub.ColorAttachmentReferences {
		if ref.Attachment >= uint32(len(r.construction.AttachmentDescriptions)) {
			return fmt.Errorf("%s: invalid color attachment %d", sd.Name, ref.Attachment)
		}
		format := r.construction.AttachmentDescriptions[ref.Attachment].Format.ToVulkan()
		for key, value := range StringVkFormat {
			if value == format {
				formats[i] = key
				break
			}
		}
	}
	return sd.validateAttachments(formats, len(sub.InputAttachmentReferences))
}

func validateStages(groups []ShaderLayoutGroup, drawType string) error {
	layout, err := mergeDescriptorLayouts(groups)
	if err != nil {
		return err
	}
	var prev *ShaderLayoutGroup
	for i := range groups {
		g := &groups[i]
		for _, l := range g.Layouts {
			if l.Binding >= 0 {
				if l.Set != 0 {
					return fmt.Errorf("%s: unsupported set %d binding %d (paged draws manage set 1 separately)", g.Type, l.Set, l.Binding)
				}
				if g.Type != "Compute" {
					if err := validateDrawBinding(g.Type, drawType, l); err != nil {
						return fmt.Errorf("%s set %d binding %d: %w", g.Type, l.Set, l.Binding, err)
					}
				}
			}
			if prev == nil || l.Source != "in" {
				continue
			}
			matches := slices.ContainsFunc(prev.Layouts, func(out ShaderLayout) bool {
				return out.Source == "out" && out.Location == l.Location && out.Component == l.Component && out.Type == l.Type &&
					out.Locations == l.Locations && out.Patch == l.Patch && slices.Equal(out.Dimensions, l.Dimensions)
			})
			if !matches {
				return fmt.Errorf("%s input location %d component %d (%s) has no matching %s output", g.Type, l.Location, l.Component, l.Type, prev.Type)
			}
		}
		prev = g
	}
	return layout.validatePoolCapacity()
}

func validateDrawBinding(stage, drawType string, l ShaderLayout) error {
	// The reduced-resolution VFX resolve samples accumulation, revealage
	// and depth directly. It has no per-draw global or shadow bindings.
	if drawType == "vfx_upsample" {
		if stage == "Fragment" && l.Binding >= 0 && l.Binding <= 2 && l.Kind == spirv.CombinedImageSampler &&
			l.Count == 1 && l.Image != nil && l.Image.Dim == "2D" && !l.Image.Arrayed && !l.Image.Multisampled {
			return nil
		}
		return fmt.Errorf("expected a single VFX resolve sampler")
	}
	switch l.Kind {
	case spirv.StorageBuffer:
		if (stage == "Vertex" || stage == "Fragment") && l.isSurfaceGI() {
			return nil
		}
		if stage == "Fragment" && (l.isSkyField() || l.isPostField() || l.isMaterialTexels()) {
			return nil
		}
		if l.Count == 1 && l.IsBuffer() && l.NonWritable {
			return nil
		}
	case spirv.UniformBuffer:
		size := globalUniformBytes
		if stage == "Fragment" && (drawType == "viewport_combine" || drawType == "viewport_combine_distortion") {
			size = viewportUniformBytes
		}
		if l.Binding == 0 && l.Count == 1 && l.Block != nil && l.Block.End <= uint64(size) {
			return nil
		}
	case spirv.CombinedImageSampler:
		if stage == "Fragment" && l.isSurfaceGIAtlas() {
			return nil
		}
		if _, ok := sceneInputIndex(l); ok && stage == "Fragment" {
			return nil
		}
		if l.Image != nil && !l.Image.Arrayed && !l.Image.Multisampled {
			if l.Binding == 1 && (l.Image.Dim == "2D" || l.Image.Dim == "Cube") {
				return nil
			}
			if l.Count <= MaxLocalLights && (l.Binding == 2 && l.Image.Dim == "2D" || l.Binding == 3 && l.Image.Dim == "Cube") {
				return nil
			}
		}
	case spirv.InputAttachment:
		if stage == "Fragment" && l.Count == 1 && l.InputAttachment >= 0 {
			return nil
		}
	}
	return fmt.Errorf("no compatible draw resource for %s x%d", l.Type, l.Count)
}

func (sd *ShaderDataCompiled) validateInterface() error {
	if sd.layoutError != nil {
		return sd.layoutError
	}
	if err := sd.validateProperties(); err != nil {
		return fmt.Errorf("%s: %w", sd.Name, err)
	}
	if sd.LayoutVersion == 0 {
		return nil
	}
	if sd.LayoutVersion != ShaderLayoutVersion {
		return fmt.Errorf("%s: unsupported shader layout version %d", sd.Name, sd.LayoutVersion)
	}
	if sd.IsCompute() {
		if len(sd.LayoutGroups) != 1 || sd.SelectLayout("Compute") == nil {
			return fmt.Errorf("%s: invalid compute layout", sd.Name)
		}
	} else if sd.SelectLayout("Vertex") == nil || sd.SelectLayout("Fragment") == nil || sd.SelectLayout("Compute") != nil {
		return fmt.Errorf("%s: expected vertex and fragment layouts", sd.Name)
	}
	if err := validateStages(sd.LayoutGroups, sd.DrawInstanceDataName()); err != nil {
		return fmt.Errorf("%s: %w", sd.Name, err)
	}
	return sd.ValidateInstanceLayout()
}

func (sd *ShaderDataCompiled) validatePush(size, flags uint32) error {
	for _, g := range sd.LayoutGroups {
		if b := g.PushConstant; b != nil && (size%4 != 0 || b.End > uint64(size) || flags&uint32(g.DescriptorFlag()) == 0) {
			return fmt.Errorf("%s %s: pipeline push range of %d bytes (flags %#x) does not cover [%d,%d)", sd.Name, g.Type, size, flags, b.Start, b.End)
		}
	}
	return nil
}

// ValidatePipeline checks the material's authored pairing without a device.
// InputAttachmentIndex indexes the subpass references, not framebuffer images.
func (sd *ShaderDataCompiled) ValidatePipeline(p *ShaderPipelineData, r *RenderPassData) error {
	if err := sd.validateInterface(); err != nil {
		return err
	}
	if sd.LayoutVersion == 0 {
		return nil
	}
	if err := sd.validatePush(p.PushConstant.Size, uint32(p.PushConstant.ShaderStageFlagsToGPU())); err != nil {
		return err
	}
	if sd.IsCompute() {
		return nil
	}
	index := p.GraphicsPipeline.Subpass
	if index >= uint32(len(r.SubpassDescriptions)) {
		return fmt.Errorf("%s: pass %s has no subpass %d", sd.Name, r.Name, index)
	}
	sub := &r.SubpassDescriptions[index]
	if sd.samplesScene {
		if (r.Name != "transparent" && r.Name != "studio-probe") || index != 0 {
			return fmt.Errorf("%s: scene sampling requires the transparent accumulation pass", sd.Name)
		}
		for _, b := range sd.drawInputs {
			if b.index < 0 || b.index >= len(sub.InputAttachmentReferences) || b.index >= len(sceneInputNames) || (b.binding != 10 && b.binding != 11) {
				return fmt.Errorf("%s: missing or incompatible scene attachment for binding %d", sd.Name, b.binding)
			}
			ref := sub.InputAttachmentReferences[b.index]
			if int(ref.Attachment) >= len(r.AttachmentDescriptions) || r.AttachmentDescriptions[ref.Attachment].Image.ExistingImage != sceneInputNames[b.index] {
				return fmt.Errorf("%s: expected %s for binding %d", sd.Name, sceneInputNames[b.index], b.binding)
			}
		}
	}
	if len(p.ColorBlendAttachments) != len(sub.ColorAttachmentReferences) {
		return fmt.Errorf("%s: pipeline %s color blend count does not match pass %s subpass %d", sd.Name, p.Name, r.Name, index)
	}
	for _, ref := range sub.InputAttachmentReferences {
		if ref.Attachment >= uint32(len(r.AttachmentDescriptions)) {
			return fmt.Errorf("%s: invalid input attachment %d", sd.Name, ref.Attachment)
		}
	}
	formats := make([]string, len(sub.ColorAttachmentReferences))
	for i, ref := range sub.ColorAttachmentReferences {
		if ref.Attachment >= uint32(len(r.AttachmentDescriptions)) {
			return fmt.Errorf("%s: invalid color attachment %d", sd.Name, ref.Attachment)
		}
		formats[i] = r.AttachmentDescriptions[ref.Attachment].Format
	}
	if index == 0 && len(sd.drawInputs) == 1 && sd.drawInputs[0] == (shaderDrawInput{0, 15}) &&
		sd.surfaceGI && sd.surfaceGIVertex && sd.surfaceGIAtlas && opaqueTileSource(r) {
		// The opt-in Vulkan compilation adds the local opaque color
		// input. The device pairing still checks the actual subpass.
		return sd.validateAttachments(formats, 1)
	}
	return sd.validateAttachments(formats, len(sub.InputAttachmentReferences))
}

func (sd *ShaderDataCompiled) validateAttachments(formats []string, inputs int) error {
	for _, l := range sd.SelectLayout("Fragment").Layouts {
		if l.Kind == spirv.InputAttachment && (l.InputAttachment < 0 || l.InputAttachment >= inputs) {
			return fmt.Errorf("%s: binding %d references missing subpass input %d", sd.Name, l.Binding, l.InputAttachment)
		}
		if l.Source != "out" {
			continue
		}
		if l.Location < 0 || uint64(l.Location)+uint64(l.Locations) > uint64(len(formats)) {
			return fmt.Errorf("%s: fragment location %d spans %d slots with %d color attachments", sd.Name, l.Location, l.Locations, len(formats))
		}
		for _, f := range formats[l.Location : l.Location+int(l.Locations)] {
			if f != "" && (strings.HasSuffix(f, "Uint") != strings.HasPrefix(l.Type, "u") || strings.HasSuffix(f, "Sint") != strings.HasPrefix(l.Type, "i")) {
				return fmt.Errorf("%s: fragment output %d (%s) is incompatible with %s", sd.Name, l.Location, l.Type, f)
			}
		}
	}
	return nil
}
