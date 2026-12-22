package svg

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"

	"kaijuengine.com/matrix"
)

type painter struct {
	budget                         rasterBudget
	ids                            map[string]*paintNode
	active                         map[*paintNode]bool
	visits, styleWork, layerPixels int
	expandedBytes                  int64
}
type canvas struct {
	img          *image.NRGBA
	transform    affine
	view         viewport
	attrs        map[string]string
	clipping     bool
	viewportMask *image.Alpha
}

// Rasterize renders static artwork to straight-alpha sRGB pixels. A zero
// dimension follows RasterSize. No image or paint state is retained by d.
func (d *Document) Rasterize(width, height int) (*image.NRGBA, error) {
	w, h, err := d.RasterSize(width, height)
	if err != nil {
		return nil, err
	}
	p := painter{ids: map[string]*paintNode{}, active: map[*paintNode]bool{}}
	root, err := p.parse(d.source)
	if err != nil {
		return nil, err
	}
	m, v, err := viewportTransform(d.metadata, viewport{float64(w), float64(h)}, root.attrs["preserveAspectRatio"])
	if err != nil {
		return nil, err
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if err := p.draw(canvas{img: dst, transform: m, view: v}, root); err != nil {
		return nil, err
	}
	return dst, nil
}

func (p *painter) layer(r image.Rectangle) (*image.NRGBA, error) {
	p.layerPixels += r.Dx() * r.Dy()
	if p.layerPixels > 48<<20 {
		return nil, errRasterBudget
	}
	return image.NewNRGBA(r), nil
}

// Nested SVGs and <symbol> instances create their own viewport. Clip in
// device coordinates so rotated instances retain the authored viewport.
func (p *painter) enterViewport(c *canvas, parent map[string]string) (bool, error) {
	a := c.attrs
	size := func(key string, basis float64) (float64, error) {
		raw := a[key]
		if parent["href"] != "" {
			raw = cmp.Or(parent[key], raw)
		}
		if raw == "" || raw == "auto" {
			return basis, nil
		}
		return userLength(raw, basis)
	}
	x, err := userLength(a["x"], c.view.w)
	if err != nil {
		return false, err
	}
	y, err := userLength(a["y"], c.view.h)
	if err != nil {
		return false, err
	}
	w, err := size("width", c.view.w)
	if err != nil {
		return false, err
	}
	h, err := size("height", c.view.h)
	if err != nil {
		return false, err
	}
	if w <= 0 || h <= 0 {
		return false, nil
	}
	c.transform = c.transform.mul(translation(x, y))
	if a["overflow"] != "visible" {
		g := geometry{budget: &p.budget, transform: c.transform}
		g.rect(0, 0, w, h, 0, 0)
		if g.err != nil {
			return false, g.err
		}
		mask, err := g.mask(c.img.Rect, false, nil)
		if err != nil || mask.Rect.Empty() {
			return false, err
		}
		if c.viewportMask != nil {
			for y := mask.Rect.Min.Y; y < mask.Rect.Max.Y; y++ {
				for x := mask.Rect.Min.X; x < mask.Rect.Max.X; x++ {
					i := mask.PixOffset(x, y)
					mask.Pix[i] = uint8((int(mask.Pix[i])*int(c.viewportMask.AlphaAt(x, y).A) + 127) / 255)
				}
			}
		}
		c.viewportMask = mask
	}
	c.view = viewport{w, h}
	if raw, ok := a["viewBox"]; ok {
		box, err := viewBox(raw)
		if err != nil {
			return false, err
		}
		tr, v, err := viewportTransform(Metadata{ViewBox: box, HasViewBox: true}, c.view, a["preserveAspectRatio"])
		if err != nil {
			return false, err
		}
		c.transform = c.transform.mul(tr)
		c.view = v
	}
	return true, nil
}

func (p *painter) draw(c canvas, n *paintNode) error {
	if p.active[n] {
		return fmt.Errorf("cyclic SVG reference at <%s>", n.tag)
	}
	if len(p.active) > 256 {
		return errRasterBudget
	}
	p.active[n] = true
	defer delete(p.active, n)
	// Count even definitions skipped while walking an expanded subtree.
	if !p.charge(n.attrs) {
		return errRasterBudget
	}
	switch n.tag {
	case "defs", "metadata", "title", "desc", "style", "linearGradient", "radialGradient", "pattern", "mask", "filter", "marker":
		return nil
	case "clipPath":
		if !c.clipping {
			return nil
		}
	case "symbol":
		if c.attrs["href"] == "" {
			return nil
		}
	}
	parent := c.attrs
	a := paintAttrs(n, parent)
	for _, key := range inherited {
		if a[key] != n.attrs[key] {
			p.expandedBytes += int64(len(a[key]))
		}
	}
	if p.expandedBytes > 64<<20 {
		return errRasterBudget
	}
	c.attrs = a
	if a["display"] == "none" {
		return nil
	}
	for _, key := range []string{"filter", "mask", "marker", "marker-start", "marker-mid", "marker-end", "vector-effect"} {
		if v := a[key]; v != "" && v != "none" {
			return fmt.Errorf("unsupported SVG %s on <%s>", key, n.tag)
		}
	}
	tr, err := parseTransform(a["transform"])
	if err != nil {
		return err
	}
	c.transform = c.transform.mul(tr)
	if n.tag == "svg" && n.parent != nil || n.tag == "symbol" {
		visible, err := p.enterViewport(&c, parent)
		if err != nil || !visible {
			return err
		}
	}
	alpha, err := fraction(a["opacity"], 1)
	if err != nil {
		return err
	}
	if c.clipping {
		alpha = 1
	}
	if alpha == 0 {
		return nil
	}
	clip := a["clip-path"]
	if clip == "none" {
		clip = ""
	}
	var shape *geometry
	switch n.tag {
	case "svg", "symbol", "g", "a", "clipPath", "use":
	default:
		if a["visibility"] == "hidden" || a["visibility"] == "collapse" {
			return nil
		}
		shape, err = p.budget.shape(n.tag, a, c.transform, c.view.w, c.view.h)
		if err != nil {
			return fmt.Errorf("<%s>: %w", n.tag, err)
		}
	}
	// A group or fill+stroke shares one opacity. Isolate it so overlapping
	// children are composited before applying the group's opacity/clip.
	dst := c.img
	isolated := clip != "" || alpha < 1 && (shape == nil || a["stroke"] != "" && a["stroke"] != "none")
	if isolated {
		c.img, err = p.layer(dst.Rect)
		if err != nil {
			return err
		}
	}
	switch {
	case n.tag == "use":
		id := strings.TrimPrefix(a["href"], "#")
		target := p.ids[id]
		if target == nil {
			return fmt.Errorf("missing SVG <use> target #%s", id)
		}
		x, err := userLength(a["x"], c.view.w)
		if err != nil {
			return err
		}
		y, err := userLength(a["y"], c.view.h)
		if err != nil {
			return err
		}
		c.transform = c.transform.mul(translation(x, y))
		if err := p.draw(c, target); err != nil {
			return err
		}
	case shape != nil:
		opacity := alpha
		if isolated {
			opacity = 1
		}
		if err := p.paintShape(c, shape, opacity); err != nil {
			return err
		}
	default:
		for _, child := range n.children {
			if err := p.draw(c, child); err != nil {
				return err
			}
		}
	}
	if isolated {
		var mask *image.NRGBA
		if clip != "" {
			target := p.ids[paintID(clip)]
			if target == nil || target.tag != "clipPath" {
				return fmt.Errorf("missing SVG clip path %q", clip)
			}
			mask, err = p.layer(dst.Rect)
			if err != nil {
				return err
			}
			cl := canvas{img: mask, view: c.view, transform: c.transform, clipping: true}
			if target.attrs["clipPathUnits"] == "objectBoundingBox" {
				if shape == nil {
					return errors.New("objectBoundingBox clip requires a shape")
				}
				cl.transform = cl.transform.mul(boxTransform(shape.bounds()))
				cl.view = viewport{1, 1}
			}
			if err := p.draw(cl, target); err != nil {
				return err
			}
		}
		for i := 0; i < len(dst.Pix); i += 4 {
			s := c.img.Pix[i : i+4]
			a := alpha * float64(s[3])
			if mask != nil {
				a *= float64(mask.Pix[i+3]) / 255
			}
			over(dst.Pix[i:i+4], color.NRGBA{R: s[0], G: s[1], B: s[2], A: uint8(a + .5)})
		}
	}
	return nil
}

// Reuse via <use>, inherited properties and gradient references can expand
// a small document into far more work than its original XML would suggest.
func (p *painter) charge(attrs map[string]string) bool {
	p.visits++
	for k, v := range attrs {
		p.expandedBytes += int64(len(k) + len(v))
	}
	return p.visits <= 200000 && p.expandedBytes <= 64<<20
}

// Straight alpha keeps RGB intact on antialiased edges for texture uploads.
func over(dst []byte, src color.NRGBA) {
	if src.A == 0 {
		return
	}
	if src.A == 255 || dst[3] == 0 {
		dst[0], dst[1], dst[2], dst[3] = src.R, src.G, src.B, src.A
		return
	}
	sa := int(src.A) * 255
	da := int(dst[3]) * (255 - int(src.A))
	sum := sa + da
	for i, v := range [3]uint8{src.R, src.G, src.B} {
		dst[i] = uint8((sa*int(v) + da*int(dst[i]) + sum/2) / sum)
	}
	dst[3] = uint8((sum + 127) / 255)
}

func (p *painter) paintShape(c canvas, g *geometry, opacity float64) error {
	order := [2]string{"fill", "stroke"}
	a := c.attrs
	if strings.HasPrefix(a["paint-order"], "stroke") {
		order = [2]string{"stroke", "fill"}
	}
	for _, kind := range order {
		raw := a[kind]
		rule := a["fill-rule"]
		alpha := 1.
		if c.clipping {
			if kind == "stroke" {
				continue
			}
			raw = "white"
			rule = a["clip-rule"]
		} else {
			if raw == "none" || raw == "" && kind == "stroke" {
				continue
			}
			f, err := fraction(a[kind+"-opacity"], 1)
			if err != nil {
				return err
			}
			alpha = f * opacity
		}
		if alpha == 0 {
			continue
		}
		var stroke *strokeStyle
		if kind == "stroke" {
			pen, err := strokeProperties(c)
			if err != nil {
				return err
			}
			if pen.width == 0 {
				continue
			}
			stroke = &pen
		}
		bounds := c.img.Rect
		if c.viewportMask != nil {
			bounds = bounds.Intersect(c.viewportMask.Rect)
		}
		mask, err := g.mask(bounds, rule == "evenodd", stroke)
		if err != nil {
			return err
		}
		if mask == nil || mask.Rect.Empty() {
			continue
		}
		ink, err := p.paint(c, g, cmp.Or(raw, "black"))
		if err != nil {
			return err
		}
		for y := mask.Rect.Min.Y; y < mask.Rect.Max.Y; y++ {
			i := c.img.PixOffset(mask.Rect.Min.X, y)
			j := mask.PixOffset(mask.Rect.Min.X, y)
			for x := mask.Rect.Min.X; x < mask.Rect.Max.X; x++ {
				if cover := mask.Pix[j]; cover != 0 {
					col := ink(float64(x)+.5, float64(y)+.5)
					coverage := float64(cover) / 255
					if c.viewportMask != nil {
						coverage *= float64(c.viewportMask.AlphaAt(x, y).A) / 255
					}
					col.A = uint8(float64(col.A)*coverage*alpha + .5)
					over(c.img.Pix[i:i+4], col)
				}
				i += 4
				j++
			}
		}
	}
	return nil
}

func strokeProperties(c canvas) (strokeStyle, error) {
	a := c.attrs
	pen := strokeStyle{lineCap: cmp.Or(a["stroke-linecap"], "butt"), lineJoin: cmp.Or(a["stroke-linejoin"], "miter")}
	var err error
	diag := c.view.diagonal()
	pen.width, err = userLength(cmp.Or(a["stroke-width"], "1"), diag)
	if err != nil || pen.width < 0 {
		return pen, errors.New("invalid stroke-width")
	}
	pen.miterLimit, err = userLength(cmp.Or(a["stroke-miterlimit"], "4"), 1)
	if err != nil || pen.miterLimit < 1 {
		return pen, errors.New("invalid stroke-miterlimit")
	}
	pen.dashOffset, err = userLength(a["stroke-dashoffset"], diag)
	if err != nil {
		return pen, err
	}
	if dash := a["stroke-dasharray"]; dash != "" && dash != "none" {
		if len(dash) > 8192 {
			return pen, errRasterBudget
		}
		var sum float64
		for _, raw := range strings.Fields(strings.ReplaceAll(dash, ",", " ")) {
			d, err := userLength(raw, diag)
			if err != nil || d < 0 || matrix.IsInf(d, 0) {
				return pen, errors.New("invalid stroke-dasharray")
			}
			pen.dash = append(pen.dash, d)
			sum += d
		}
		if sum == 0 {
			pen.dash = nil
		}
	}
	return pen, nil
}

func fraction(raw string, fallback float64) (float64, error) {
	if raw == "" {
		return fallback, nil
	}
	n, unit, err := number(raw)
	if err != nil || unit != "" && unit != "%" {
		return 0, fmt.Errorf("invalid SVG fraction %q", raw)
	}
	if unit == "%" {
		n /= 100
	}
	return max(0., min(float64(n), 1)), nil
}
