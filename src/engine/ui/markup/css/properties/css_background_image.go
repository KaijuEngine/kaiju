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
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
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
	if strings.HasPrefix(path, "data:") {
		tex, err = ui.CSSDataTexture(host, path)
	} else {
		tex, err = host.TextureCache().Texture(elm.AssetPath(path), textures.TextureFilterLinear)
	}
	if err != nil {
		return err
	}
	panel.SetBackground(tex)
	panel.SetColor(matrix.ColorWhite())
	// A plain CSS background image is not a nine-patch: ensureBGExists arms
	// an 8px default BorderLen for panel_bg-style panels, which would warp
	// sprite sampling (the nine-slice remap spans the whole atlas).
	// border-image-slice can re-arm it explicitly.
	panel.Base().ShaderData().BorderLen = matrix.Vec2Zero()
	// Standard CSS background semantics: the image starts at its natural
	// size anchored at 0 0; background-size/background-position refine it.
	// The atlas UV rect is then recomputed per frame (ShaderData.setSize2d).
	panel.Base().ShaderData().SetCSSBackgroundImage()
	return nil
}
