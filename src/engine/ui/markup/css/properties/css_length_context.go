package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func cssLengthContext(elm *document.Element, host *engine.Host, basis float32) style.LengthContext {
	c := style.LengthContext{PixelScale: elm.UIScale(), FontSize: elm.CSSFontSize(), RootFontSize: elm.CSSRootFontSize(), PercentBasis: basis, ParentFontSize: elm.CSSParentFontSize()}
	if host != nil && host.Window != nil {
		c.PixelScale = host.UIScale()
		c.ViewportWidth = float32(host.Window.GameWidth())
		c.ViewportHeight = float32(host.Window.GameHeight())
	}
	return c
}
func cssContainingSize(panel *ui.Panel) (float32, float32) {
	s := panel.CSSContainingSize()
	return float32(s.X()), float32(s.Y())
}
