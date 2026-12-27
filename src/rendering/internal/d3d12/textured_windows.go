//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import "errors"

// TexturedRange selects consecutive records in a shared instance buffer.
type TexturedRange struct {
	Texture *Texture
	Count   uint32
}

func (d *Device) drawTexturedRanges(layout []binding, b Bindings, indices uint32, instances uintptr) error {
	if indices == 0 || len(layout) != 1 || layout[0] != (binding{1, 1, view2D}) || b.Textured[0].Texture != b.Textures[1][0] {
		return errors.New("invalid textured draw layout")
	}
	// drawProgram has already bound the first texture. Use the same pipeline,
	// mesh, constants and instance view for all remaining material instances.
	var first uintptr
	for i, r := range b.Textured {
		if r.Texture == nil || r.Texture.image == 0 || r.Count == 0 || first+uintptr(r.Count) > instances {
			return errors.New("invalid textured instance range")
		}
		if i != 0 {
			if err := d.bindSingleTexture(r.Texture, b.MaxAnisotropy); err != nil {
				return err
			}
		}
		scalarCall(d.list, 13, uintptr(indices), uintptr(r.Count), uintptr(b.FirstIndex), 0, first)
		first += uintptr(r.Count)
	}
	if first != instances {
		return errors.New("incomplete textured instance stream")
	}
	return nil
}
