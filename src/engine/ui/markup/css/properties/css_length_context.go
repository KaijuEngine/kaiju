package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
)

func cssLengthContext(elm *document.Element, host *engine.Host, basis float32) style.LengthContext {
	c := style.LengthContext{PixelScale: rendering.UIScale, FontSize: elm.CSSFontSize(), RootFontSize: elm.CSSRootFontSize(), PercentBasis: basis, ParentFontSize: 16}
	if elm != nil {
		c.ParentFontSize = elm.Parent.Value().CSSFontSize()
	}
	if host != nil && host.Window != nil {
		c.ViewportWidth = float32(host.Window.Width())
		c.ViewportHeight = float32(host.Window.Height())
	}
	return c
}
func cssContainingSize(panel *ui.Panel) (float32, float32) {
	s := panel.CSSContainingSize()
	return s.X(), s.Y()
}
