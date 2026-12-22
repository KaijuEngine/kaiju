package gilab

import (
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"kaijuengine.com/matrix"
)

type typefaces map[int]font.Face

func loadFonts() typefaces {
	faces := typefaces{}
	for _, size := range []int{13, 14, 15, 17, 23} {
		data := goregular.TTF
		if size == 17 || size == 23 {
			data = gobold.TTF
		}
		parsed, err := opentype.Parse(data)
		if err != nil {
			panic(err)
		}
		f, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			panic(err)
		}
		faces[size] = f
	}
	return faces
}

type button struct {
	rect  image.Rectangle
	click func()
}
type canvas struct {
	*image.RGBA
	*Lab
}

func rgb(c uint32) color.RGBA { return color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255} }

var (
	bg     = rgb(0x10151c)
	panel  = rgb(0x19222d)
	raised = rgb(0x273443)
	text   = rgb(0xeaf0f5)
	muted  = rgb(0xa9bacb)
	mint   = rgb(0x73e6c2)
	amber  = rgb(0xffbd70)
	sky    = rgb(0x78cfff)
	coral  = rgb(0xff7068)
)

func (c canvas) rect(x, y, w, h int, col color.RGBA) {
	draw.Draw(c.RGBA, image.Rect(x, y, x+w, y+h), image.NewUniform(col), image.Point{}, draw.Src)
}
func (c canvas) label(x, y, size int, col color.RGBA, s string) {
	d := font.Drawer{Dst: c.RGBA, Src: image.NewUniform(col), Face: c.fonts[size], Dot: fixed.P(x, y)}
	d.DrawString(s)
}
func (c canvas) button(x, y, w int, label, help string, active bool, fn func()) {
	fill, ink := raised, text
	if active {
		fill, ink = mint, bg
	}
	c.rect(x, y+2, w, 26, fill)
	c.rect(x+2, y, w-4, 30, fill)
	c.rect(x+1, y+1, w-2, 28, fill)
	width := font.MeasureString(c.fonts[14], label).Round()
	c.label(x+(w-width)/2, y+20, 14, ink, label)
	c.control(image.Rect(x, y, x+w, y+30), label, help, fn)
}

func (c canvas) control(rect image.Rectangle, title, help string, fn func()) {
	c.buttons = append(c.buttons, button{rect, fn})
	c.tip(rect, title, help)
}

func viewportPoint(x, y scalar) image.Point {
	return image.Pt(vx+min(vw-1, max(0, int(x*vw))), vy+min(vh-1, max(0, int(y*vh))))
}

func (c canvas) point(p vec) (image.Point, bool) {
	x, y := c.project(p)
	return viewportPoint(x, y), x >= 0 && x <= 1 && y >= 0 && y <= 1
}
func (c canvas) segment(a, b vec, col color.RGBA, width, alpha scalar) {
	p, q, ok := c.camera.clip(a, b)
	if !ok {
		return
	}
	c.stroke(viewportPoint(c.camera.uv(p)), viewportPoint(c.camera.uv(q)), col, width, alpha)
}
func (c canvas) stroke(p, q image.Point, col color.RGBA, width, alpha scalar) {
	dx, dy := q.X-p.X, q.Y-p.Y
	count := max(matrix.Abs(dx), matrix.Abs(dy), 1)
	radius := int(width + 1)
	// Walk the major axis and blend the cross section into the diagram.
	for i := 0; i <= count; i++ {
		t := scalar(i) / scalar(count)
		x, y := scalar(p.X)+t*scalar(dx), scalar(p.Y)+t*scalar(dy)
		for j := -radius; j <= radius; j++ {
			a, b := int(x+.5), int(y+.5)
			if matrix.Abs(dx) > matrix.Abs(dy) {
				b += j
			} else {
				a += j
			}
			if a < vx || b < vy || a >= vx+vw || b >= vy+vh {
				continue
			}
			d := max(matrix.Abs(scalar(a)-x), matrix.Abs(scalar(b)-y))
			f := alpha * min(1, max(0, width+.5-d))
			base := c.RGBAAt(a, b)
			blend := func(u, v byte) byte { return byte(scalar(u)*(1-f) + scalar(v)*f) }
			c.SetRGBA(a, b, color.RGBA{blend(base.R, col.R), blend(base.G, col.G), blend(base.B, col.B), 255})
		}
	}
}
func (c canvas) dot(p image.Point, r int, col color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			i, j := p.X+x, p.Y+y
			if i >= vx && j >= vy && i < vx+vw && j < vy+vh && x*x+y*y <= r*r {
				c.SetRGBA(i, j, col)
			}
		}
	}
}

func (c canvas) overlayPaths(list []link, points []vertex) {
	h := c.origins[c.picked]
	switch c.overlay {
	case chain:
		for i := 1; i < len(points); i++ {
			a, b := points[i-1].pos, points[i].pos
			if c.hop != 0 && i != c.hop {
				c.segment(a, b, text, .8, .28)
				continue
			}
			ink := mint
			if i == 1 {
				ink = amber
			}
			c.segment(a, b, bg, 2.6, .8)
			c.segment(a, b, ink, 1.3, 1)
		}
		for i, vertex := range points {
			q, visible := c.point(vertex.pos)
			if !visible {
				continue
			}
			q.X = min(vx+vw-13, max(q.X, vx+13))
			q.Y = min(vy+vh-13, max(q.Y, vy+13))
			ink := mint
			if i <= 1 {
				ink = amber
			}
			if c.hop != 0 && i != c.hop && i != c.hop-1 {
				ink = muted
			}
			if i == c.hop && c.hop != 0 {
				c.dot(q, 15, text)
			}
			c.dot(q, 12, bg)
			c.dot(q, 10, ink)
			c.label(q.X-4, q.Y+5, 14, bg, string("L012345"[i]))
		}
		if len(points) > 0 {
			return
		}
	case rays, single:
		if c.covered[c.picked] {
			break
		}
		if cache := c.cache; cache != nil {
			if cache.age(c.picked) == 0 {
				break
			}
			count := cache.batchSize(cache.lookup[c.picked] - 1)
			for k := range count {
				p, d := cache.direction(c.solution, c.picked, k, count)
				q := c.transport.trace(p, d, 100)
				col := sky
				if q.face < 0 {
					col = amber
					q.pos = p.Add(d.Scale(4))
					if d[2] < 0 {
						q.pos = p.Add(d.Scale(-p[2] / d[2]))
					}
				}
				if a := c.world.shutter; a.active && a.blocks(p, d, 100) && (q.face < 0 || a.blocksHit(p, d, &c.faces[q.face])) {
					q.pos = p.Add(d.Scale((a.plane - p[a.axis]) / d[a.axis]))
					col = coral
				}
				c.segment(p, q.pos, col, 1.2, 1)
				if end, ok := c.point(q.pos); ok {
					c.dot(end, 4, col)
				}
			}
			break
		}
		n := min(c.opts.samples, 48)
		for i := range n {
			k := i * c.opts.samples / n
			if c.overlay == single {
				k = c.rayIndex
			}
			p, q := c.ray(c.picked, k)
			col := sky
			if q.face < 0 {
				col = amber
			}
			width, alpha := scalar(.85), scalar(.68)
			if c.overlay == single {
				width, alpha = 2, 1
			}
			if stop, blocked := c.blocker(p, q); blocked {
				c.segment(p, stop.pos, sky, width, alpha)
				col = coral
				c.segment(stop.pos, q.pos, col, width, 1)
				if pt, ok := c.point(stop.pos); ok {
					c.dot(pt, 5, bg)
					c.dot(pt, 3, coral)
				}
			} else {
				c.segment(p, q.pos, col, width, alpha)
			}
			if end, ok := c.point(q.pos); ok {
				c.dot(end, 3, col)
			}
			if c.overlay == single {
				break
			}
		}
	case connections:
		for i := min(12, len(list)) - 1; i >= 0; i-- {
			e := list[i]
			if e.energy <= 0 {
				continue
			}
			source := c.origins[e.id].pos
			c.segment(source, h.pos, mint, .6+2*e.energy/list[0].energy, .85)
			if q, ok := c.point(source); ok {
				c.dot(q, 5, bg)
				c.dot(q, 3, mint)
			}
		}
	}
	f := c.faces[h.face]
	corners := [4]vec{}
	for i, uv := range [][2]scalar{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
		v := h.pos
		v[f.u] += f.du * uv[0] / 2
		v[f.v] += f.dv * uv[1] / 2
		corners[i] = v
	}
	for i, a := range corners {
		b := corners[(i+1)%4]
		c.segment(a, b, bg, 2.4, 1)
		c.segment(a, b, amber, 1.2, 1)
	}
	if p, ok := c.point(h.pos); ok {
		c.dot(p, 4, bg)
		c.dot(p, 2, amber)
	}
}
