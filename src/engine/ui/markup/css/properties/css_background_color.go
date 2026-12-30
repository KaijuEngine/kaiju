/******************************************************************************/
/* css_background_color.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package properties

import (
	"fmt"
	"path"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (p BackgroundColor) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if len(values) != 1 {
		return fmt.Errorf("Expected exactly 1 value but got %d", len(values))
	}

	if k := values.Keyword(); k == "initial" || k == "unset" {
		return p.Reset(panel, elm, host)
	}
	isLabel := elm.UI.IsType(ui.ElementTypeLabel)
	// Native textures and CSS URL images keep their own modulation.
	applyPanelColor := false
	if !isLabel {
		bg := elm.UI.ToPanel().Background()
		// load.Texture caches the shared solid fill as "square.png". A
		// subsequent class or hover change must be able to recolor that fill.
		applyPanelColor = bg == nil || bg.Key == assets.TextureSquare || string(bg.Key) == path.Base(assets.TextureSquare)
	}

	hex := values[0].Str
	if hex == "inherit" {
		if isLabel {
			// A label's font now blends against its calculated surface (the
			// real opaque color behind it, resolved by walking up the panel
			// tree), so "inherit" needs no work: leaving the label background
			// transparent makes the text track whatever the parent renders.
			return nil
		}
		if applyPanelColor || panel.HasCSSBackgroundImage() {
			pBase := panel.Base()
			pBase.AddEvent(ui.EventTypeRender, func() {
				if pBase.Entity().Parent != nil {
					p := ui.FirstPanelOnEntity(pBase.Entity().Parent)
					c := p.CSSBackgroundColor()
					panel.SetCSSBackgroundColor(c)
					if !panel.HasCSSBackgroundImage() {
						panel.SetColor(c)
					}
				}
			})
		}
		return nil
	}

	color, err := paintColor(values[0], panel.ForegroundColor())
	if err != nil {
		return err
	}

	if isLabel {
		elm.UI.ToLabel().SetBGColor(color)
		return nil
	}
	panel.SetCSSBackgroundColor(color)
	if panel.Base().IsType(ui.ElementTypeCheckbox) || panel.HasCSSBackgroundImage() {
		return nil
	}
	if applyPanelColor || panel.Base().Type() == ui.ElementTypeImage {
		panel.SetColor(color)
	}
	if panel.Base().IsType(ui.ElementTypeInput) {
		panel.Base().ToInput().SetBGColor(color)
	} else if panel.Base().IsType(ui.ElementTypeTextArea) {
		panel.Base().ToTextArea().SetBGColor(color)
	}
	// Child text no longer needs its background pushed down: each label resolves
	// its own opaque surface by walking up the panel tree (CalculatedBGColor),
	// which composites partial transparency correctly at every level.
	return nil
}
