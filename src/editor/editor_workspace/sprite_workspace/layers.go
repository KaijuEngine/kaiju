package sprite_workspace

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"kaijuengine.com/editor/editor_overlay/content_selector"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

type layerEditor struct {
	index     int
	variation int // zero selects the default visibility set
	images    map[string]image.Image
}

func (s *layerEditor) selected(d *v.SpriteDocument) *v.Variation {
	if s.variation <= 0 || s.variation > len(d.Variations) {
		return nil
	}
	return &d.Variations[s.variation-1]
}

func layerShown(l v.SpriteLayer, variation *v.Variation) bool {
	if variation != nil {
		return slices.Contains(variation.Layers, l.ID)
	}
	return l.Visible
}

func (w *Workspace) refreshLayers() {
	s, d := &w.stack, &w.doc
	n := len(d.Layers)
	s.index = max(0, min(n-1, s.index))
	s.variation = min(s.variation, len(d.Variations))
	variation := s.selected(d)
	var l v.SpriteLayer
	if n > 0 {
		l = d.Layers[s.index]
	}
	w.text("layerInfo", fmt.Sprintf("Layer %d of %d", min(n, s.index+1), n))
	for _, id := range []string{"prevLayer", "nextLayer", "layerName", "layerX", "layerY", "layerPX", "layerPY", "layerTint", "layerOpacity", "layerOrder", "layerVisible", "deleteLayer", "saveVar"} {
		w.el(id).UI.SetDisabled(n == 0)
	}
	for _, id := range []string{"renameVar", "removeVar"} {
		w.el(id).UI.SetDisabled(variation == nil)
	}
	for id, value := range map[string]any{"layerName": l.Name, "layerX": l.Offset[0], "layerY": l.Offset[1], "layerPX": l.Pivot[0], "layerPY": l.Pivot[1], "layerTint": l.Tint.Hex(), "layerOpacity": l.Opacity, "layerOrder": l.Order} {
		w.field(id, value)
	}
	w.active("layerVisible", layerShown(l, variation))
	if layerShown(l, variation) {
		w.text("layerVisible", "Visible")
	} else {
		w.text("layerVisible", "Hidden")
	}
	name, info := "", "Default visibility"
	if variation != nil {
		name = variation.Name
		info = fmt.Sprintf("%d of %d · %s", s.variation, len(d.Variations), variation.Name)
	}
	w.field("varName", name)
	w.text("variationInfo", info)
}

func (w *Workspace) layerAction(el *document.Element) {
	if w.mode != "layers" || w.model == nil {
		return
	}
	id := el.Attribute("id")
	if id == "addImage" {
		model := w.model
		w.ed.BlurInterface()
		_, err := content_selector.Show(w.ed, "Texture", func(texture string) {
			w.ed.FocusInterface()
			if texture == "" || model != w.model {
				return
			}
			cc, err := w.ed.Cache().Read(texture)
			if err == nil {
				_, size, e := w.ed.Cache().SpriteTexture(w.ed.ProjectFileSystem(), texture)
				err = e
				if err == nil {
					w.addLayer(v.SpriteLayer{Name: cc.Path, Texture: texture, Pivot: matrix.Vec2FromArray(size).Scale(.5)})
				}
			}
			w.report(err)
		}, w.ed.FocusInterface)
		if err != nil {
			w.ed.FocusInterface()
			w.report(err)
		}
		return
	}
	if id == "addRegion" {
		r := w.doc.Regions[w.index]
		w.addLayer(v.SpriteLayer{Name: r.Name, Region: r.ID, Pivot: r.Pivot})
		return
	}
	d := w.model.Document()
	value := ""
	if el.IsInput() {
		value = w.input(id)
	}
	if id == "saveVar" || id == "renameVar" {
		value = w.input("varName")
	}
	err := w.stack.edit(&d, id, value)
	if err == nil {
		err = w.model.Edit(d)
	}
	w.refresh()
	w.report(err)
}

func (w *Workspace) addLayer(l v.SpriteLayer) {
	d := w.model.Document()
	l.ID = uuid.NewV7().String()
	l.Tint, l.Opacity, l.Visible = matrix.ColorWhite(), 1, true
	l.Order = int32(len(d.Layers))
	l.Offset = matrix.Vec2FromArray(d.Regions[0].Size).Scale(.5)
	if variation := w.stack.selected(&d); variation != nil {
		variation.Layers = append(variation.Layers, l.ID)
		l.Visible = false
	}
	d.Layers = append(d.Layers, l)
	if err := w.model.Edit(d); err != nil {
		w.report(err)
		return
	}
	w.stack.index = len(d.Layers) - 1
	w.refresh()
}

func (s *layerEditor) edit(d *v.SpriteDocument, id, value string) error {
	n := len(d.Layers)
	if n == 0 {
		return nil
	}
	variation := s.selected(d)
	l := &d.Layers[s.index]
	switch id {
	case "prevLayer":
		s.index = (s.index + n - 1) % n
	case "nextLayer":
		s.index = (s.index + 1) % n
	case "prevVar":
		s.variation = (s.variation + len(d.Variations)) % (len(d.Variations) + 1)
	case "nextVar":
		s.variation = (s.variation + 1) % (len(d.Variations) + 1)
	case "saveVar":
		if value == "" {
			return fmt.Errorf("Enter a variation name first.")
		}
		item := v.Variation{ID: uuid.NewV7().String(), Name: value}
		for _, part := range d.Layers {
			if layerShown(part, variation) {
				item.Layers = append(item.Layers, part.ID)
			}
		}
		d.Variations = append(d.Variations, item)
		s.variation = len(d.Variations)
	case "varName", "renameVar":
		if variation != nil {
			variation.Name = value
		} else {
			return s.edit(d, "saveVar", value)
		}
	case "removeVar":
		if variation != nil {
			d.Variations = slices.Delete(d.Variations, s.variation-1, s.variation)
			s.variation = 0
		}
	case "layerVisible":
		if variation == nil {
			l.Visible = !l.Visible
		} else if i := slices.Index(variation.Layers, l.ID); i >= 0 {
			variation.Layers = slices.Delete(variation.Layers, i, i+1)
		} else {
			variation.Layers = append(variation.Layers, l.ID)
		}
	case "deleteLayer":
		for i := range d.Variations {
			item := &d.Variations[i]
			item.Layers = slices.DeleteFunc(item.Layers, func(key string) bool { return key == l.ID })
		}
		d.Layers = slices.Delete(d.Layers, s.index, s.index+1)
		if len(d.Layers) == 0 {
			d.Variations = nil
		}
	case "layerName":
		l.Name = value
	case "layerOrder":
		order, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return err
		}
		l.Order = int32(order)
	case "layerTint":
		if _, err := strconv.ParseUint(strings.TrimPrefix(value, "#"), 16, 32); err != nil {
			return err
		}
		c, err := matrix.ColorFromHexString(value)
		if err != nil {
			return err
		}
		l.Tint = c
	default:
		dst := map[string]*matrix.Float{"layerX": &l.Offset[0], "layerY": &l.Offset[1], "layerPX": &l.Pivot[0], "layerPY": &l.Pivot[1], "layerOpacity": &l.Opacity}[id]
		if dst == nil {
			return fmt.Errorf("unknown layer field %q", id)
		}
		num, err := strconv.ParseFloat(value, 32)
		if err != nil {
			return err
		}
		*dst = matrix.Float(num)
	}
	return nil
}

// Paint directly into the viewport so large source documents and external
// pivots cannot allocate an unbounded intermediate composite.
func (w *Workspace) paintLayers(dst *image.RGBA) {
	c, s := &w.view, &w.stack
	size := w.canvasSize()
	checkerboard(dst, c.box(matrix.Vec4i{0, 0, size[0], size[1]}))
	id := ""
	if variation := s.selected(&w.doc); variation != nil {
		id = variation.ID
	}
	stack, err := w.doc.ResolveLayers(id, "")
	if err != nil {
		w.report(err)
		return
	}
	if s.images == nil {
		s.images = map[string]image.Image{}
	}
	for _, l := range stack {
		var src image.Image = w.source
		if l.Texture != "" && l.Texture != w.doc.Texture {
			if src = s.images[l.Texture]; src == nil {
				src, err = w.model.LayerImage(l.Texture)
				if err != nil {
					w.report(err)
					continue
				}
				s.images[l.Texture] = src
			}
		}
		f, err := w.doc.LayerFrame(l, matrix.Vec2i{int32(src.Bounds().Dx()), int32(src.Bounds().Dy())})
		if err != nil {
			w.report(err)
			continue
		}
		drawLayer(dst, c, src, l, f)
	}
	w.text("zoom", fmt.Sprintf("%.0f%%", 100*c.scale))
	w.report(w.present("canvas", dst))
}

func drawLayer(dst *image.RGBA, c *canvas, src image.Image, l v.SpriteLayer, f v.Frame) {
	origin := c.screen(l.Offset.Subtract(l.Pivot).Add(matrix.Vec2FromArray(f.Trim)))
	width, height := matrix.Float(f.Source[2]), matrix.Float(f.Source[3])
	end := origin.Add(matrix.Vec2{width, height}.Scale(c.scale))
	area := image.Rect(pixel(origin[0]), pixel(origin[1]), pixel(end[0]), pixel(end[1])).Intersect(dst.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		sy := int(f.Source[1]) + int((matrix.Float(y)+.5-origin[1])/c.scale)
		for x := area.Min.X; x < area.Max.X; x++ {
			sx := int(f.Source[0]) + int((matrix.Float(x)+.5-origin[0])/c.scale)
			drawLayerPixel(dst, x, y, src.At(sx, sy), l)
		}
	}
}

func drawLayerPixel(dst *image.RGBA, x, y int, sample color.Color, l v.SpriteLayer) {
	r, g, b, a := sample.RGBA()
	alpha := l.Tint[3] * l.Opacity
	remain := 1 - matrix.Float(a)/65535*alpha
	base := dst.RGBAAt(x, y)
	ch := func(v uint32, t matrix.Float, b byte) byte {
		return byte(matrix.Float(v)/257*t*alpha + matrix.Float(b)*remain + .5)
	}
	dst.SetRGBA(x, y, color.RGBA{ch(r, l.Tint[0], base.R), ch(g, l.Tint[1], base.G), ch(b, l.Tint[2], base.B), 255})
}
