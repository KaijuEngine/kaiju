package properties

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine/ui/paint"
)

func applyBorderImage(panel *ui.Panel, e *document.Element, host *engine.Host, property string, values style.Values) error {
	v, err := values.BorderImage(property)
	if err != nil {
		return err
	}
	b := panel.BorderImage()
	switch property {
	case "border-image-source":
		b.Source = nil
		if v.URL != "" {
			b.Source, err = paint.DecodeCSSImage(v.URL)
			if err != nil {
				return err
			}
		}
	case "border-image-repeat":
		b.Repeat = v.Repeat
	default:
		var sides [4]paint.Metric
		for i, t := range v.Sides {
			m := paint.Metric{Unit: t.Unit, Value: float32(t.Num)}
			if t.Str == "auto" {
				m.Unit = "auto"
			} else if t.Unit != "" && t.Unit != "%" {
				m.Unit = "px"
				m.Value, err = t.ResolveLength(cssLengthContext(e, host, 0))
				if err != nil {
					return err
				}
			}
			sides[i] = m
		}
		switch property {
		case "border-image-width":
			b.Width = sides
		case "border-image-outset":
			b.Outset = sides
		case "border-image-slice":
			b.Slice = sides
			b.Fill = v.Fill
		}
	}
	panel.SetBorderImage(b)
	return nil
}
func (BorderImageSource) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	b := panel.BorderImage()
	b.Source = nil
	panel.SetBorderImage(b)
	return nil
}
