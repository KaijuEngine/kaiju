// Copyright (c) 2015-present Brent Farris. MIT License.

package materialbuild

import (
	"fmt"

	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
)

// VirtualBindings resolves the public sampler list in graph order, after
// texture overrides. Append private bindings so Stage indices stay stable.
func VirtualBindings(slots []rendering.MaterialTextureData, layout materials.RendererLayout, products map[string]materials.VirtualTexture) ([]rendering.VirtualTextureBinding, error) {
	if len(slots) != len(layout.Samplers) {
		return nil, fmt.Errorf("saved and editable texture layouts differ")
	}
	var bindings []rendering.VirtualTextureBinding
	for i, src := range slots {
		v, ok := products[src.Texture]
		if !ok || layout.Samplers[i].Resident && !v.NeedsGrid() {
			continue
		}
		if v.UDIMCols != 0 || v.UDIMRows != 0 {
			if v.UDIMCols < 1 || v.UDIMCols > 10 || v.UDIMRows < 1 || v.Width%v.UDIMCols != 0 || v.Height%v.UDIMRows != 0 {
				return nil, fmt.Errorf("virtual texture %q: invalid UDIM grid %d x %d", src.Texture, v.UDIMCols, v.UDIMRows)
			}
		}
		if v.Width < 1 || v.Width > 65536 || v.Height < 1 || v.Height > 65536 {
			return nil, fmt.Errorf("virtual texture %q: unsupported source dimensions %d x %d", src.Texture, v.Width, v.Height)
		}
		if v.TextureID == 0 {
			v.TextureID = materials.VirtualTextureID(src.Texture)
		}
		table := len(slots) + 2*len(bindings)
		bindings = append(bindings, rendering.VirtualTextureBinding{
			Slot: i, Table: table, Atlas: table + 1,
			Width: v.Width, Height: v.Height, Linear: v.Linear, TextureID: v.TextureID,
			UDIMCols: v.UDIMCols, UDIMRows: v.UDIMRows,
			Resident: layout.Samplers[i].Resident,
		})
	}
	return bindings, nil
}
