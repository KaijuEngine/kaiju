//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"encoding/binary"
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

// Stock materials carry selection in the instance flags. Without the world
// attachments and combine pass, direct-to-display rendering loses the outline.
// Read the captured records so selection changes follow the displayed frame.
func (p *RenderPassGroup) hasSelectionOutline(view RenderViewFrame) bool {
	for i := range p.draws {
		draw := &p.draws[i]
		offset, ok := outlineFlagsOffset(&draw.material.Shader.data)
		if !ok {
			continue
		}
		for j := range draw.instanceGroups {
			group := &draw.instanceGroups[j]
			if group.destroyed || !group.MatchesLayer(view.LayerMask()) {
				continue
			}
			if state := group.viewStates[view.Key()]; state != nil && state.frameData.hasOutline(group.instanceSize, offset) {
				return true
			}
		}
	}
	return false
}

func outlineFlagsOffset(sd *ShaderDataCompiled) (int, bool) {
	vertex := sd.SelectLayout("Vertex")
	if vertex == nil || sd.InstanceLayout == nil {
		return 0, false
	}
	for _, l := range vertex.Layouts {
		if l.Source != "in" || l.Name != "flags" || l.Type != "uint" {
			continue
		}
		for _, a := range sd.InstanceLayout.Attributes {
			if int(a.Location) == l.Location {
				return int(a.Offset), true
			}
		}
	}
	return 0, false
}

func (f *DrawInstanceFrameData) hasOutline(stride, offset int) bool {
	if stride < offset+4 {
		return false
	}
	for i := 0; i < f.visibleCount && offset+4 <= len(f.raw); i++ {
		if binary.LittleEndian.Uint32(f.raw[offset:])&1 != 0 { // selection_outline.glsl
			return true
		}
		offset += stride
	}
	return false
}

func (b *direct3D) drawOverlay(pass *RenderPassGroup, view RenderViewFrame, globals *GlobalShaderData) error {
	if err := b.BeginOverlay(); err != nil {
		return err
	}
	defer b.EndOverlay()
	// Match the unjittered projection and display extent used for picking.
	if t := b.temporal; t != nil && t.active {
		u := *globals
		u.Projection, u.ScreenSize = t.key.projection, t.key.viewSize
		globalUniformLayout.pack(unsafe.Pointer(&b.globals[0]), unsafe.Pointer(&u))
		defer globalUniformLayout.pack(unsafe.Pointer(&b.globals[0]), unsafe.Pointer(globals))
	}
	return b.drawPass(pass, view, [MaxCascades]*d3d12.Texture{}, -1)
}

func (b *direct3D) drawEditorPass(pass *RenderPassGroup, view RenderViewFrame) error {
	p := pass.renderPass
	target, err := b.BeginIDs(p.construction.Name == "editor_selection")
	if err != nil {
		return err
	}
	w, h := b.SurfaceExtent()
	p.textures[0].native = target
	p.textures[0].Width, p.textures[0].Height = int(w), int(h)
	err = b.drawPass(pass, view, [MaxCascades]*d3d12.Texture{}, -1)
	return errors.Join(err, b.EndIDs(target))
}

func (b *direct3D) drawStudioProbe(pass *RenderPassGroup, view RenderViewFrame, shadows [MaxCascades]*d3d12.Texture) error {
	p := pass.renderPass
	if len(p.construction.SubpassDescriptions) == 0 {
		return errors.New("missing D3D12 Studio probe subpass")
	}
	colors := p.construction.SubpassDescriptions[0].ColorAttachmentReferences
	images, err := b.BeginProbe(len(colors))
	if err != nil {
		return err
	}
	defer b.EndProbe()
	if len(p.textures) != len(images) {
		p.textures = make([]Texture, len(images))
	}
	w, h := b.SurfaceExtent()
	for i := range images {
		format := p.construction.AttachmentDescriptions[colors[i].Attachment].Format
		p.textures[i].TextureId = TextureId{native: &images[i], Width: int(w), Height: int(h), Format: format}
	}
	return b.drawPass(pass, view, shadows, -1)
}
