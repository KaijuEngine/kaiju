//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
)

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
