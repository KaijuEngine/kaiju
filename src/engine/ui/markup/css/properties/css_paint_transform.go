package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func applyIndividualTransform(component ui.TransformComponent, property string, panel *ui.Panel, e *document.Element, v style.Values, h *engine.Host) error {
	values := v.TransformFunctions(property)
	size := panel.Base().Layout().PixelSize()
	t, err := values.Transform(cssLengthContext(e, h, 0), [2]float32(size))
	if err != nil {
		return err
	}
	panel.SetCSSComponent(component, t.Matrix, len(values) > 0 && values[0].IsFunction())
	return nil
}

func (TransformOrigin) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetPaintOrigin(matrix.Vec2{.5, .5})
	return nil
}
func (Transform) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	panel.SetCSSTransform(matrix.Vec2{1, 1}, matrix.Vec2{}, false)
	return nil
}
func processPaintOrigin(panel *ui.Panel, values style.Values, ctx style.LengthContext) error {
	origin, offset, err := values.TransformOriginComponents(ctx)
	if err == nil {
		panel.SetCSSOrigin(matrix.Vec2(origin), matrix.Vec2(offset))
	}
	return err
}
