package ui_workspace

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"image/png"
	"strconv"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// Sample the clean worker output, even with a guide or hover outline directly
// under the pointer. The PNG dimensions already include the worker's DPR.
func canvasSample(data []byte, p, viewport matrix.Vec2) (string, error) {
	if !(canvasRect{size: viewport}).contains(p) {
		return "", errors.New("sample a point inside the viewport")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bounds := img.Bounds()
	x := min(bounds.Dx()-1, int(p[0]/viewport[0]*matrix.Float(bounds.Dx())))
	y := min(bounds.Dy()-1, int(p[1]/viewport[1]*matrix.Float(bounds.Dy())))
	pixel := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
	return fmt.Sprintf("#%02x%02x%02x", pixel.R, pixel.G, pixel.B), nil
}

type canvasSlices struct {
	key   string
	size  matrix.Vec2
	value [4]matrix.Float // source texels, CSS top/right/bottom/left
	fill  bool
}

func newCanvasSlices(key, css string, size matrix.Vec2) canvasSlices {
	s := canvasSlices{key: key, size: size}
	values, err := style.ParseValues(css).BorderImage("border-image-slice")
	if err != nil {
		values, _ = style.ParseValues("25% fill").BorderImage("border-image-slice")
	}
	s.fill = values.Fill
	for i, v := range values.Sides {
		n := matrix.Float(v.Num)
		span := size[1-i%2]
		if v.Unit == "%" {
			n = n * span / 100
		}
		s.value[i] = min(span, n)
	}
	return s
}

func (s canvasSlices) css() string {
	var parts []string
	for _, n := range s.value {
		parts = append(parts, strconv.FormatFloat(float64(n), 'f', -1, 32))
	}
	if s.fill {
		parts = append(parts, "fill")
	}
	return strings.Join(parts, " ")
}

func (s canvasSlices) line(i int, source canvasRect, dpi matrix.Float) canvasRect {
	r := source
	axis := 1 - i%2
	t := s.value[i] / s.size[axis]
	if i == 1 || i == 2 {
		t = 1 - t
	}
	r.at[axis] += source.size[axis]*t - dpi
	r.size[axis] = 2 * dpi
	return r
}

func (s canvasSlices) move(i int, p matrix.Vec2, source canvasRect) canvasSlices {
	axis := 1 - i%2
	t := (p[axis] - source.at[axis]) / source.size[axis]
	if i == 1 || i == 2 {
		t = 1 - t
	}
	s.value[i] = matrix.Clamp(matrix.Round(t*s.size[axis]), 0, max(0, s.size[axis]-s.value[(i+2)%4]))
	return s
}

func (w *UIWorkspace) startSlices() bool {
	c := &w.canvas
	b := c.box(w.canvasPath())
	source, err := style.ParseValues(b.css("border-image-source")).BorderImage("border-image-source")
	if b.key == "" || err != nil || source.URL == "" {
		w.status(w.Host.Messages.Label("editor.studio.selectALayerWithARendered", "Select a layer with a rendered frame texture first."))
		return false
	}
	tex, err := w.Host.TextureCache().Texture(source.URL, textures.TextureFilterLinear)
	if err != nil {
		w.status(studioDiagnostic(w.Host.Messages, err.Error()))
		return false
	}
	w.element("sliceSource").UIPanel.SetBackground(tex)
	w.element("sliceSource").UI.ShaderData().BorderLen = matrix.Vec2Zero()
	size := tex.Size()
	if metric, _ := w.metrics[b.path].(map[string]any); metric != nil {
		if dims, _ := metric["borderImageSize"].([]any); len(dims) == 2 {
			x, _ := dims[0].(float64)
			y, _ := dims[1].(float64)
			if x > 0 && y > 0 {
				size = matrix.Vec2{matrix.Float(x), matrix.Float(y)}
			}
		}
	}
	if size[0] <= 0 || size[1] <= 0 {
		w.status(w.Host.Messages.Label("editor.studio.frameTextureUnavailable", "Frame texture unavailable."))
		return false
	}
	c.slices = newCanvasSlices(b.key, b.css("border-image-slice"), size)
	return true
}

func (c *canvasState) sliceArea() canvasRect {
	scale := min(c.area[0]/c.slices.size[0], c.area[1]/c.slices.size[1]) * .75
	size := c.slices.size.Scale(scale)
	return canvasRect{c.area.Subtract(size).Scale(.5), size}
}

func (w *UIWorkspace) drawSliceGuides() string {
	c := &w.canvas
	if c.tool != "drawSlices" {
		w.element("sliceMatte").UI.Hide()
		w.element("sliceSource").UI.Hide()
		for i := range 4 {
			w.element("sliceLine" + strconv.Itoa(i)).UI.Hide()
		}
		return ""
	}
	source := c.sliceArea()
	s := c.slices
	if c.drag.mode == "drawSlices" {
		s = s.move(c.drag.handle, c.drag.point, source)
	}
	w.canvasPlace("sliceMatte", canvasRect{size: c.area}, true)
	w.canvasPlace("sliceSource", source, true)
	for i := range 4 {
		w.canvasPlace("sliceLine"+strconv.Itoa(i), s.line(i, source, c.dpi), true)
	}
	return w.Host.Messages.FormatLabel("editor.studio.reportSlices", "Slices    {cuts}   /   Esc to exit", localization.Args{"cuts": s.css()})
}
