package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/editor/project/navcook"
	"kaijuengine.com/engine/navdebug"
	nav "kaijuengine.com/engine/systems/navigation"
	"kaijuengine.com/matrix"
)

func (w *workspace) navigationFrame(ctx context.Context, a Args) (navdebug.Frame, navpreview.State, error) {
	d, err := w.a.Snapshot(ctx)
	if err != nil {
		return navdebug.Frame{}, navpreview.State{}, err
	}
	input, err := navcook.Extract(d.Stage, d.NavigationReader())
	if err != nil {
		return navdebug.Frame{}, navpreview.State{}, err
	}
	return navpreview.Offline(ctx, input, w.overlay, a)
}

func visitNavigationMap(f navdebug.Frame, visit func(navdebug.Primitive)) bool {
	return navdebug.Visit(f, nav.Position{-1e6, -1e6, -1e6}, nav.Position{1e6, 1e6, 1e6}, visit)
}

// The windowless map uses the same world primitives as Stage. Positive X
// points right and positive Z points down. Filter stacked floors with minY/maxY.
func (w *workspace) captureNavigation(ctx context.Context, a Args) (mcp.Result, error) {
	o := struct{ Width, Height int }{960, 540}
	raw, err := json.Marshal(a)
	if err != nil {
		return mcp.Result{}, err
	}
	if json.Unmarshal(raw, &o) != nil || o.Width < 64 || o.Width > 2048 || o.Height < 64 || o.Height > 2048 {
		return mcp.Result{}, errors.New("navigation dimensions must be 64..2048")
	}
	frame, state, err := w.navigationFrame(ctx, nil)
	if err != nil {
		return mcp.Result{}, err
	}
	var list []navdebug.Primitive
	lo, hi := nav.Position{1e6, 1e6, 1e6}, nav.Position{-1e6, -1e6, -1e6}
	state.Truncated = visitNavigationMap(frame, func(p navdebug.Primitive) {
		list = append(list, p)
		for i, v := range [3]nav.Position{p.A, p.B, p.C} {
			if i == 2 && p.Width > 0 {
				break
			}
			for j := range v {
				lo[j] = min(lo[j], v[j])
				hi[j] = max(hi[j], v[j])
			}
		}
	})
	state.Primitives = len(list)
	if len(list) == 0 {
		return mcp.Result{}, errors.New("no visible navigation primitives, adjust filters")
	}
	scale := min(float32(o.Width-32)/max(.1, hi[0]-lo[0]), float32(o.Height-32)/max(.1, hi[2]-lo[2]))
	project := func(p nav.Position) nav.Vec2 {
		return nav.Vec2{float32(o.Width)/2 + (p[0]-(lo[0]+hi[0])/2)*scale, float32(o.Height)/2 + (p[2]-(lo[2]+hi[2])/2)*scale}
	}
	img := image.NewRGBA(image.Rect(0, 0, o.Width, o.Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{17, 24, 33, 255}), image.Point{}, draw.Src)
	// Paint edges last to keep them legible on top of translucent areas.
	for _, line := range []bool{false, true} {
		for _, p := range list {
			if line != (p.Width > 0) {
				continue
			}
			if err := ctx.Err(); err != nil {
				return mcp.Result{}, err
			}
			paintPrimitive(img, project(p.A), project(p.B), project(p.C), p.Width, p.Color)
		}
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Data: state, PNG: buf.Bytes()}, nil
}

func paintPrimitive(img *image.RGBA, a, b, c nav.Vec2, width float32, col matrix.Color) {
	blend := func(x, y int) {
		if !image.Pt(x, y).In(img.Rect) {
			return
		}
		i := img.PixOffset(x, y)
		for j := range 3 {
			img.Pix[i+j] = uint8(matrix.Clamp(matrix.Float(img.Pix[i+j])*(1-col[3])+255*col[j]*col[3], 0, 255))
		}
	}
	if width > 0 {
		n := max(1, int(math.Ceil(float64(b.Subtract(a).Length()))))
		r := int(min(width*.5, 12))
		for i := 0; i <= n; i++ {
			pt := a.Add(b.Subtract(a).Scale(float32(i) / float32(n)))
			for y := -r; y <= r; y++ {
				for x := -r; x <= r; x++ {
					blend(int(pt[0])+x, int(pt[1])+y)
				}
			}
		}
		return
	}
	// Scan each row at pixel centres with a half-open fill convention.
	for y := int(min(a[1], b[1], c[1])); y <= int(max(a[1], b[1], c[1])); y++ {
		sy := float32(y) + .5
		left, right := float32(img.Rect.Max.X), float32(0)
		tri := [4]nav.Vec2{a, b, c, a}
		for j := range 3 {
			p, q := tri[j], tri[j+1]
			if (sy < p[1]) == (sy < q[1]) {
				continue
			}
			x := p[0] + (q[0]-p[0])*(sy-p[1])/(q[1]-p[1])
			left, right = min(left, x), max(right, x)
		}
		for x := int(left + .5); x < int(right+.5); x++ {
			blend(x, y)
		}
	}
}
