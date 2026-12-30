/******************************************************************************/
/* css_background_image.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func (p BackgroundImage) applyURL(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("Expected exactly 1 value but got %d", len(values))
	}
	path, err := values[0].URL()
	if err != nil {
		return err
	}
	if path == "" {
		return fmt.Errorf("background-image url is empty")
	}
	var tex *rendering.Texture
	var slice *textures.NineSlice
	if strings.HasPrefix(path, "data:") {
		tex, err = ui.CSSDataTexture(host, path)
	} else {
		key := elm.AssetPath(path)
		var meta *textures.TextureMeta
		meta, err = assets.ReadTextureMeta(host.AssetDatabase(), key)
		if err != nil {
			return fmt.Errorf("background-image %q: %w", key, err)
		}
		slice = meta.EffectiveNineSlice("")
		if err := slice.Validate(); err != nil {
			return fmt.Errorf("background-image %q: %w", key, err)
		}
		tex, err = host.TextureCache().Texture(key, textures.TextureFilterLinear)
	}
	if err != nil {
		return err
	}
	panel.SetCSSBackgroundImage(tex, slice)
	return nil
}

func (BackgroundImage) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	if panel.Base().IsType(ui.ElementTypeLabel) {
		return nil
	}
	panel.ClearCSSBackgroundImage()
	panel.SetGradients("", nil)
	return nil
}
