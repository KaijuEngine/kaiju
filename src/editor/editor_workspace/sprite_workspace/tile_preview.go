package sprite_workspace

import (
	"fmt"
	"image"
	"image/color"

	"golang.org/x/image/draw"
	v "kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// A read-only view avoids allocating a rotated copy of a large source image.
type tileImage struct {
	image.Image
	rect         image.Rectangle
	turns        int
	flipX, flipY bool
}

func (src tileImage) Bounds() image.Rectangle {
	w, h := src.rect.Dx(), src.rect.Dy()
	if src.turns%2 != 0 {
		w, h = h, w
	}
	return image.Rect(0, 0, w, h)
}
func (src tileImage) At(x, y int) color.Color {
	w, h := src.rect.Dx(), src.rect.Dy()
	switch src.turns {
	case 1:
		x, y = y, h-1-x
	case 2:
		x, y = w-1-x, h-1-y
	case 3:
		x, y = w-1-y, x
	}
	if src.flipX {
		x = w - 1 - x
	}
	if src.flipY {
		y = h - 1 - y
	}
	return src.Image.At(src.rect.Min.X+x, src.rect.Min.Y+y)
}

func tileRect(r v.Region) image.Rectangle {
	s := r.Source
	return image.Rect(int(s[0]), int(s[1]), int(s[0]+s[2]), int(s[1]+s[3]))
}

func (w *Workspace) paintTile(dst *image.RGBA) {
	c, s := &w.view, &w.tiles
	base := w.tileRegion()
	region := base
	tile := v.Tile{Pivot: region.Pivot}
	if t := s.selected(&w.doc); t != nil {
		tile = *t
		if s.terrain.preview.ID != "" {
			tile = s.terrain.preview
			region, _ = w.doc.Region(tile.Region)
		}
	}
	center := matrix.Vec2FromArray(base.Size).Scale(.5)
	trim := matrix.Vec2FromArray(region.Trim)
	corner := func(p matrix.Vec2) matrix.Vec2 {
		return c.screen(center.Add(tile.Point(p, s.turns, s.flipX, s.flipY)))
	}
	a := corner(trim)
	b := corner(trim.Add(matrix.Vec2{matrix.Float(region.Source[2]), matrix.Float(region.Source[3])}))
	area := image.Rect(pixel(a[0]), pixel(a[1]), pixel(b[0]), pixel(b[1]))
	cell := c.box(matrix.Vec4i{0, 0, base.Size[0], base.Size[1]})
	checkerboard(dst, cell)
	src := tileImage{w.source, tileRect(region), s.turns, s.flipX, s.flipY}
	draw.NearestNeighbor.Scale(dst, area, src, src.Bounds(), draw.Over, nil)
	outline(dst, cell, color.RGBA{110, 189, 213, 255})
	if s.collision {
		w.paintTileShape(dst, tile, matrix.Vec2FromArray(base.Size))
	}
	mark := corner(tile.Pivot)
	x, y := pixel(mark[0]), pixel(mark[1])
	amber := color.RGBA{255, 193, 87, 255}
	fill(dst, image.Rect(x-6, y-1, x+7, y+1), amber)
	fill(dst, image.Rect(x-1, y-6, x+1, y+7), amber)
	w.report(w.present("canvas", dst))
	w.text("zoom", fmt.Sprintf("%.0f%%", 100*c.scale))

	// The region list previews the next source. The palette always shows
	// the original orientation so temporary flips cannot obscure the entry.
	preview := w.el("preview").UI.Layout().PixelSize()
	if preview[0] >= 2 && preview[1] >= 2 {
		img := raster(&c.thumbnail, preview)
		paintTileThumbnail(img, img.Bounds().Inset(12), w.source, w.doc.Regions[w.index])
		w.report(w.present("preview", img))
	}
	palette := w.el("tilePalette").UI.Layout().PixelSize()
	if palette[0] < tilesPerPage || palette[1] < 2 {
		return
	}
	strip := raster(&s.palette, palette)
	first := s.index / tilesPerPage * tilesPerPage
	for i := first; i < min(first+tilesPerPage, len(w.doc.Tiles)); i++ {
		r, _ := w.doc.Region(w.doc.Tiles[i].Region)
		col := i - first
		box := image.Rect(col*strip.Bounds().Dx()/tilesPerPage, 0, (col+1)*strip.Bounds().Dx()/tilesPerPage, strip.Bounds().Dy())
		if s.index == i {
			outline(strip, box.Inset(2), amber)
		}
		paintTileThumbnail(strip, box.Inset(8), w.source, r)
	}
	w.report(w.present("tilePalette", strip))
}

func paintTileThumbnail(dst *image.RGBA, box image.Rectangle, src *image.NRGBA, r v.Region) {
	if box.Empty() {
		return
	}
	rect := tileRect(r)
	size := matrix.Vec2{matrix.Float(rect.Dx()), matrix.Float(rect.Dy())}
	size = size.Scale(min(matrix.Float(box.Dx())/size[0], matrix.Float(box.Dy())/size[1]))
	width, height := max(1, pixel(size[0])), max(1, pixel(size[1]))
	x, y := box.Min.X+(box.Dx()-width)/2, box.Min.Y+(box.Dy()-height)/2
	composite(dst, image.Rect(x, y, x+width, y+height), src, rect)
}
