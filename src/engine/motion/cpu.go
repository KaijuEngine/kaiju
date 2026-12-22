package motion

import (
	"context"
	"errors"
	"image"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"kaijuengine.com/matrix"
)

// Headless captures consume the same ordered, clipped triangles as the GPU.
// Bound overdraw independently from output size: even a thin diagonal can
// require visiting every pixel in its bounding box.
const (
	maxRasterSize      = 4096
	maxRasterTriangles = 250_000
	maxRasterWork      = 100_000_000
)

func raster(ctx context.Context, width, height int, tris []triangle) (*image.RGBA, error) {
	return rasterInto(ctx, nil, width, height, tris)
}

func rasterInto(ctx context.Context, dst *image.RGBA, width, height int, tris []triangle) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if width < 1 || height < 1 || width > maxRasterSize || height > maxRasterSize {
		return nil, errors.New("motion: capture dimensions must be in [1,4096]")
	}
	if len(tris) > maxRasterTriangles {
		return nil, errors.New("motion: too many capture triangles")
	}
	if dst == nil {
		dst = image.NewRGBA(image.Rect(0, 0, width, height))
	} else {
		// A subimage may have a nonzero origin and share padding with its
		// parent. Only touch the width of the requested image on each row.
		row := width * 4
		if dst.Stride < row || len(dst.Pix) < row || (len(dst.Pix)-row)/dst.Stride < height-1 {
			return nil, errors.New("motion: invalid capture image buffer")
		}
		for y := range height {
			clear(dst.Pix[y*dst.Stride:][:row])
		}
	}
	// Assign disjoint rows to workers. Each sees the same paint order and
	// absolute pixel coordinates (including the neighbors used for AA).
	// Avoid fan-out for thumbnails or very short captures.
	workers := max(1, min(runtime.GOMAXPROCS(0), 16, height/32, width*height/32768))
	if err := rasterRows(ctx, dst, tris, workers); err != nil {
		return nil, err
	}
	return dst, nil
}

func rasterRows(ctx context.Context, dst *image.RGBA, tris []triangle, workers int) error {
	height := dst.Rect.Dy()
	var work atomic.Int64
	work.Store(maxRasterWork)
	render := func(i int) error {
		start, end := i*height/workers, (i+1)*height/workers
		lo, hi := matrix.Float(start), matrix.Float(end)
		for j := range tris {
			if err := ctx.Err(); err != nil {
				return err
			}
			// Dense strokes mostly live in a single stripe. Reject empty
			// stripes before setting up fixed-point edges. The first and
			// last workers still check vertices outside the image bounds.
			v := &tris[j].v
			if start > 0 && v[0].pos[1] < lo && v[1].pos[1] < lo && v[2].pos[1] < lo ||
				end < height && v[0].pos[1] >= hi && v[1].pos[1] >= hi && v[2].pos[1] >= hi {
				continue
			}
			if err := rasterTriangle(ctx, dst, &tris[j], start, end, &work); err != nil {
				return err
			}
		}
		return nil
	}
	if workers == 1 {
		return render(0)
	}
	var group sync.WaitGroup
	errs := make([]error, workers)
	for i := range workers {
		group.Go(func() { errs[i] = render(i) })
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// Fixed-point edge equations and the top-left fill rule give adjacent
// triangles exactly one owner for every shared sample, even at low opacity.
const subpixel = 256

type samplePoint struct{ x, y int64 }
type edgeEquation struct{ dx, dy, c, bias int64 }

func edgeOf(a, b samplePoint) edgeEquation {
	dx, dy := b.x-a.x, b.y-a.y
	e := edgeEquation{-dy, dx, a.x*b.y - a.y*b.x, 0}
	if dy > 0 || (dy == 0 && dx < 0) {
		e.bias = -1
	}
	return e
}

func (e edgeEquation) at(p samplePoint) int64 { return e.dx*p.x + e.dy*p.y + e.c }

func rasterTriangle(ctx context.Context, dst *image.RGBA, t *triangle, start, end int, work *atomic.Int64) error {
	var pts [3]samplePoint
	for j, v := range t.v {
		if !(matrix.Abs(v.pos[0]) <= 1e6 && matrix.Abs(v.pos[1]) <= 1e6) {
			return errors.New("motion: invalid capture position")
		}
		pts[j] = samplePoint{int64(matrix.Round(v.pos[0] * subpixel)), int64(matrix.Round(v.pos[1] * subpixel))}
	}
	a, b, c := pts[0], pts[1], pts[2]
	area := edgeOf(a, b).at(c)
	if area == 0 {
		return nil
	}
	v0, v1, v2 := t.v[0], t.v[1], t.v[2]
	if area < 0 {
		b, c = c, b
		v1, v2 = v2, v1
		area = -area
	}
	x0 := max(0, int(min(a.x, b.x, c.x)/subpixel))
	y0 := max(start, int(min(a.y, b.y, c.y)/subpixel))
	x1 := min(dst.Rect.Dx(), int((max(a.x, b.x, c.x)+subpixel-1)/subpixel))
	y1 := min(end, int((max(a.y, b.y, c.y)+subpixel-1)/subpixel))
	if x0 >= x1 || y0 >= y1 {
		return nil
	}
	if work.Add(-int64((x1-x0)*(y1-y0))) < 0 {
		return errors.New("motion: capture overdraw budget exceeded")
	}
	e0, e1, e2 := edgeOf(b, c), edgeOf(c, a), edgeOf(a, b)
	inv := 1 / matrix.Float(area)
	du, dv := v1.uv.Subtract(v0.uv), v2.uv.Subtract(v0.uv)
	gu, gv := v1.grad.Subtract(v0.grad), v2.grad.Subtract(v0.grad)
	dx := du.Scale(matrix.Float(e1.dx*subpixel) * inv).Add(dv.Scale(matrix.Float(e2.dx*subpixel) * inv))
	dy := du.Scale(matrix.Float(e1.dy*subpixel) * inv).Add(dv.Scale(matrix.Float(e2.dy*subpixel) * inv))
	p := &t.ink
	var glyphRange matrix.Float
	if p.kind == iImage || p.kind == iText {
		if p.pixels == nil || p.pixels.Bounds().Empty() {
			return errors.New("motion: missing capture texture")
		}
		if p.kind == iText && p.half[0] != 0 {
			r := p.pixels.Bounds()
			fw := dx.Abs().Add(dy.Abs())
			glyphRange = max(1, .5*(p.half[0]/(matrix.Float(r.Dx())*max(fw[0], 1e-6))+p.half[1]/(matrix.Float(r.Dy())*max(fw[1], 1e-6))))
		}
	}
	// A rounded box's signed distance changes by at most the length
	// of the local displacement. Beyond the radius and both derivative
	// steps, filled pixels are guaranteed full coverage, even under shear.
	fillRect := p.kind == iRect && p.stroke == 0 && p.blur == 0
	var interior matrix.Vec2
	if fillRect {
		margin := p.radius + max(1e-6, dx.Length()+dy.Length())
		interior = p.half.Subtract(matrix.Vec2{margin, margin})
	}
	for y := y0; y < y1; y++ {
		if y%16 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		pos := samplePoint{int64(x0*subpixel + subpixel/2), int64(y*subpixel + subpixel/2)}
		for x := x0; x < x1; x++ {
			w0, w1, w2 := e0.at(pos), e1.at(pos), e2.at(pos)
			pos.x += subpixel
			if w0+e0.bias < 0 || w1+e1.bias < 0 || w2+e2.bias < 0 {
				continue
			}
			u, v := matrix.Float(w1)*inv, matrix.Float(w2)*inv
			uv := matrix.Vec2{v0.uv[0] + du[0]*u + dv[0]*v, v0.uv[1] + du[1]*u + dv[1]*v}
			grad := matrix.Vec2{v0.grad[0] + gu[0]*u + gv[0]*v, v0.grad[1] + gu[1]*u + gv[1]*v}
			coverage := v0.coverage + u*(v1.coverage-v0.coverage) + v*(v2.coverage-v0.coverage)
			offset := y*dst.Stride + x*4
			if p.kind == iMesh || fillRect && matrix.Abs(uv[0]) <= interior[0] && matrix.Abs(uv[1]) <= interior[1] {
				src := paintColor(p, grad)
				src[3] *= float32(coverage)
				over(dst.Pix[offset:offset+4], src, p.blend)
				continue
			}
			// dFdx/dFdy compare adjacent fragments in a 2x2 quad. Odd
			// pixels use the preceding neighbor for distance derivatives.
			sx, sy := dx, dy
			if x&1 != 0 {
				sx = sx.Scale(-1)
			}
			if y&1 != 0 {
				sy = sy.Scale(-1)
			}
			src := shade(p, uv, grad, sx, sy, glyphRange)
			src[3] *= float32(coverage)
			over(dst.Pix[offset:offset+4], src, p.blend)
		}
	}
	return nil
}

func shapeDistance(p *ink, uv matrix.Vec2) matrix.Float {
	if p.kind == iEllipse {
		q := uv.Divide(p.half)
		k := q.Length()
		if k == 0 {
			return -min(p.half[0], p.half[1])
		}
		return k * (k - 1) / q.Divide(p.half).Length()
	}
	q := uv.Abs().Subtract(p.half).Add(matrix.Vec2{p.radius, p.radius})
	return (matrix.Vec2{max(q[0], 0), max(q[1], 0)}).Length() + min(max(q[0], q[1]), 0) - p.radius
}

func paintColor(p *ink, grad matrix.Vec2) matrix.Color {
	c := p.a
	if p.gradient != 0 {
		t := grad[0]
		if p.gradient == 2 {
			t = grad.Length()
		}
		c = mixRGBA(c, p.b, float32(matrix.Clamp(t, 0, 1)))
	}
	return c
}

// Keep the distance fields, gradients and MSDF coverage in step with
// renderer/src/motion.frag. dx and dy are one screen pixel in local units.
func shade(p *ink, uv, grad, dx, dy matrix.Vec2, glyphRange matrix.Float) matrix.Color {
	c := paintColor(p, grad)
	switch p.kind {
	case iRect, iEllipse:
		d := shapeDistance(p, uv)
		if p.blur > 0 {
			if p.stroke > 0 {
				d = matrix.Abs(d) - .5*p.stroke
			}
			f := max(d, 0) / p.blur
			c[3] *= float32(math.Exp(float64(-.5 * f * f)))
		} else {
			diff := matrix.Vec2{shapeDistance(p, uv.Add(dx)) - d, shapeDistance(p, uv.Add(dy)) - d}
			if p.stroke > 0 {
				d = matrix.Abs(d) - .5*p.stroke
			}
			c[3] *= float32(matrix.Clamp(.5-d/max(diff.Length(), 1e-6), 0, 1))
		}
	case iText:
		s := bilinear(p.pixels, uv)
		a := s[3]
		if glyphRange > 0 {
			m := max(min(s[0], s[1]), min(max(s[0], s[1]), s[2]))
			a = min(1, max(0, (m-.5)*float32(glyphRange)+.5))
		}
		a = .5 * (a + a*a*(3-2*a))
		l := min(1, max(0, (.2126*c[0]+.7152*c[1]+.0722*c[2]-.25)/.75))
		c[3] *= a + .9*l*l*(3-2*l)*a*(1-a)
	case iImage:
		s := bilinear(p.pixels, uv)
		if s[3] > 0 {
			for j := range 3 {
				c[j] *= s[j] / s[3]
			}
		}
		c[3] *= s[3]
	}
	return c
}

func mixRGBA(a, b matrix.Color, t float32) matrix.Color {
	for j := range a {
		a[j] += (b[j] - a[j]) * t
	}
	return a
}

func texel(img image.Image, x, y int) matrix.Color {
	if p, ok := img.(*image.RGBA); ok {
		c := p.RGBAAt(x, y)
		return matrix.Color{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}
	}
	r, g, b, a := img.At(x, y).RGBA()
	return matrix.Color{float32(r) / 65535, float32(g) / 65535, float32(b) / 65535, float32(a) / 65535}
}

func bilinear(img image.Image, uv matrix.Vec2) matrix.Color {
	r := img.Bounds()
	x := matrix.Clamp(uv[0]*matrix.Float(r.Dx())-.5, 0, matrix.Float(r.Dx()-1))
	y := matrix.Clamp(uv[1]*matrix.Float(r.Dy())-.5, 0, matrix.Float(r.Dy()-1))
	x0, y0 := int(x)+r.Min.X, int(y)+r.Min.Y
	x1, y1 := min(r.Max.X-1, x0+1), min(r.Max.Y-1, y0+1)
	u, v := float32(x-matrix.Float(int(x))), float32(y-matrix.Float(int(y)))
	return mixRGBA(mixRGBA(texel(img, x0, y0), texel(img, x1, y0), u), mixRGBA(texel(img, x0, y1), texel(img, x1, y1), u), v)
}

// dst is premultiplied, just like the GPU's UI accumulation target.
func over(dst []byte, c matrix.Color, mode Blend) {
	alpha := min(1, max(0, c[3]))
	if alpha == 0 {
		return
	}
	if alpha == 1 && mode == Normal {
		for i := range 3 {
			dst[i] = byte(min(255, max(0, c[i]*255+.5)))
		}
		dst[3] = 255
		return
	}
	for i := range 3 {
		d := float32(dst[i])
		value := c[i]*alpha*255 + d*(1-alpha)
		switch mode {
		case Additive:
			value = c[i]*alpha*255 + d
		case Multiply:
			value = d * (1 - alpha + alpha*c[i])
		}
		dst[i] = byte(min(255, max(0, value+.5)))
	}
	if mode != Multiply {
		dst[3] = byte(min(255, 255*alpha+float32(dst[3])*(1-alpha)+.5))
	}
	if mode == Additive {
		// Additive light over translucent pixels can exceed the normal
		// source-over alpha. Keep the accumulated color representable as
		// premultiplied RGBA when encoding a transparent PNG.
		dst[3] = max(dst[3], dst[0], dst[1], dst[2])
	}
}
