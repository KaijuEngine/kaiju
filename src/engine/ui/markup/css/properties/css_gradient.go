package properties

import (
	"fmt"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine/ui/paint"
	"kaijuengine.com/matrix"
)

func (p BackgroundImage) Process(panel *ui.Panel, elm *document.Element, values style.Values, host *engine.Host) error {
	if k := values.Keyword(); k == "none" || k == "initial" || k == "unset" {
		return p.Reset(panel, elm, host)
	}
	if len(values) == 0 {
		return fmt.Errorf("empty background image")
	}
	if values[0].Str != "linear-gradient" {
		if err := p.applyURL(panel, elm, values, host); err != nil {
			return err
		}
		panel.SetGradients("", nil)
		return nil
	}
	var images []paint.Gradient
	for _, layer := range values.Groups() {
		if len(layer) != 1 {
			return fmt.Errorf("expected one image per layer")
		}
		g, err := layer[0].LinearGradient()
		if err != nil {
			return err
		}
		image := paint.Gradient{Degrees: g.Degrees, Stops: make([]paint.GradientStop, 0, len(g.Stops))}
		for _, stop := range g.Stops {
			image.Stops = append(image.Stops, paint.GradientStop{At: stop.At, Color: matrix.Color(stop.Color.Resolve(panel.ForegroundColor()))})
		}
		images = append(images, image)
	}
	panel.ClearCSSBackgroundImage()
	panel.SetGradients(values.CSS(), images)
	return nil
}
func (p BackgroundSize) Process(panel *ui.Panel, e *document.Element, v style.Values, h *engine.Host) error {
	pairs, err := v.BackgroundPairs(true, cssLengthContext(e, h, 0))
	if err != nil {
		return err
	}
	panel.SetGradientMetrics(true, pairs)
	if len(pairs) == 1 {
		if sd := panel.Base().ShaderData(); sd != nil {
			sd.SetCSSBackgroundSize(pairs[0][0], pairs[0][1])
			sd.SetCSSBackgroundImage()
		}
	}
	return nil
}
func (p BackgroundPosition) Process(panel *ui.Panel, e *document.Element, v style.Values, h *engine.Host) error {
	pairs, err := v.BackgroundPairs(false, cssLengthContext(e, h, 0))
	if err != nil {
		return err
	}
	panel.SetGradientMetrics(false, pairs)
	if len(pairs) == 1 {
		if sd := panel.Base().ShaderData(); sd != nil {
			sd.SetCSSBackgroundPositionX(pairs[0][0])
			sd.SetCSSBackgroundPositionY(pairs[0][1])
			sd.SetCSSBackgroundImage()
		}
	}
	return nil
}
