package properties

import (
	"fmt"
	"strings"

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
		b.Sprite = paint.SpriteBorder{}
		if strings.HasPrefix(v.URL, "data:") {
			b.Source, err = paint.DecodeCSSImage(v.URL)
			if err != nil {
				return err
			}
		} else if v.URL != "" {
			if host == nil || host.AssetDatabase() == nil || strings.ContainsAny(v.URL, "/\\:") || v.URL == "." || v.URL == ".." {
				return fmt.Errorf("border-image-source requires an indexed texture ID or a data URL")
			}
			if err = b.LoadSource(v.URL, host.AssetDatabase().Read); err != nil {
				return err
			}
		}
	case "border-image-repeat":
		b.Repeat = v.Repeat
		b.HasRepeat = true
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
			b.HasWidth = true
		case "border-image-outset":
			b.Outset = sides
		case "border-image-slice":
			b.Slice = sides
			b.HasSlice = true
			b.Fill = v.Fill
		}
	}
	panel.SetBorderImage(b)
	return nil
}
func (BorderImageSource) Reset(panel *ui.Panel, _ *document.Element, _ *engine.Host) error {
	b := panel.BorderImage()
	b.Source = nil
	b.Sprite = paint.SpriteBorder{}
	panel.SetBorderImage(b)
	return nil
}

func (BorderImageSlice) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	b := p.BorderImage()
	b.Slice, b.Fill, b.HasSlice = paint.DefaultBorderImage().Slice, false, false
	p.SetBorderImage(b)
	return nil
}
func (BorderImageRepeat) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	b := p.BorderImage()
	b.Repeat, b.HasRepeat = paint.DefaultBorderImage().Repeat, false
	p.SetBorderImage(b)
	return nil
}
func (BorderImageWidth) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	b := p.BorderImage()
	b.Width, b.HasWidth = paint.DefaultBorderImage().Width, false
	p.SetBorderImage(b)
	return nil
}
func (BorderImageOutset) Reset(p *ui.Panel, _ *document.Element, _ *engine.Host) error {
	b := p.BorderImage()
	b.Outset = paint.DefaultBorderImage().Outset
	p.SetBorderImage(b)
	return nil
}
