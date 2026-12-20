package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
)

func (Transform) Process(panel *ui.Panel, e *document.Element, v style.Values, h *engine.Host) error {
	size := panel.Base().Layout().PixelSize()
	t, err := v.Transform(cssLengthContext(e, h, 0), [2]float32{float32(size.X()), float32(size.Y())})
	if err != nil {
		return err
	}
	panel.SetCSSAffine([6]float64(t.Matrix), len(v) != 0 && v[0].IsFunction())
	return nil
}
