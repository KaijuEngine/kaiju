// Copyright (c) 2015-present Brent Farris. MIT License.
package content_workspace

import (
	"fmt"
	"image"
	"image/color"

	"golang.org/x/image/draw"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// Keep both images registered to the same rectangle, including when the
// candidate has a different resolution. Zoom about the pointer.
func (w *compressionDialog) update(float64) {
	if !w.active || w.before == nil || w.after == nil || w.doc == nil || w.paused || w.confirmClose {
		return
	}
	el, ok := w.doc.GetElementById("photo")
	if !ok {
		return
	}
	size := el.UI.Layout().PixelSize()
	if size[0] < 8 || size[1] < 8 {
		return
	}
	size = size.Scale(min(1, 1536/max(size[0], size[1])))
	size[0], size[1] = matrix.Round(size[0]), matrix.Round(size[1])
	dirty := size != w.size
	w.size = size
	mouse := &w.owner.Host.Window.Mouse
	win := w.owner.Host.Window
	inside := el.UI.PaintContainsPoint(win.NavigationCenteredPosition())
	if pt, valid := el.UI.CursorPositionInBox(); valid && (inside || win.Navigation.Owns(w) && win.Navigation.Pending()) {
		g, gesture := win.Navigation.Take(w, inside)
		if mouse.Scrolled() || gesture {
			w.pan.AddAssign(g.Pan.Scale(size[0] / el.UI.Layout().PixelSize()[0]))
			zoom := min(32, max(1, w.zoom*g.Scale*matrix.Pow(1.25, matrix.Float(mouse.ScrollY))))
			for i := range 2 {
				v := (pt[i] - 0.5) * size[i]
				w.pan[i] = v - (v-w.pan[i])*zoom/w.zoom
			}
			w.zoom = zoom
			dirty = true
		}
		if mouse.Held(hid.MouseButtonRight) && !mouse.Pressed(hid.MouseButtonRight) {
			for i := range 2 {
				w.pan[i] += (pt[i] - w.last[i]) * size[i]
			}
			dirty = true
		}
		if w.view == "split" && (mouse.Pressed(hid.MouseButtonLeft) || mouse.Held(hid.MouseButtonLeft)) {
			cut := min(100, max(0, int(pt[0]*100+0.5)))
			dirty = dirty || cut != w.split
			w.split = cut
		}
		w.last = pt
	}
	if !dirty {
		return
	}
	x, y := int(size[0]), int(size[1])
	width, height := w.before.Rect.Dx(), w.before.Rect.Dy()
	scale := w.zoom * min(size[0]/matrix.Float(width), size[1]/matrix.Float(height))
	sx, sy := max(1, int(matrix.Float(width)*scale)), max(1, int(matrix.Float(height)*scale))
	for i, limit := range []matrix.Float{matrix.Float(max(0, sx-x)) / 2, matrix.Float(max(0, sy-y)) / 2} {
		w.pan[i] = min(limit, max(-limit, w.pan[i]))
	}
	left, top := (x-sx)/2+int(w.pan[0]), (y-sy)/2+int(w.pan[1])
	box := image.Rect(left, top, left+sx, top+sy)
	img := image.NewRGBA(image.Rect(0, 0, x, y))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{12, 14, 18, 255}), image.Point{}, draw.Src)
	paint := func(dst *image.RGBA, src *image.NRGBA) {
		if scale >= 1 {
			draw.NearestNeighbor.Scale(dst, box, src, src.Rect, draw.Over, nil)
		} else {
			draw.ApproxBiLinear.Scale(dst, box, src, src.Rect, draw.Over, nil)
		}
	}
	if w.view != "candidate" {
		paint(img, w.before)
	}
	switch w.view {
	case "candidate":
		paint(img, w.after)
	case "split":
		cut := x * w.split / 100
		paint(img.SubImage(image.Rect(cut, 0, x, y)).(*image.RGBA), w.after)
		draw.Draw(img, image.Rect(cut, 0, cut+1, y), image.NewUniform(color.RGBA{255, 237, 203, 255}), image.Point{}, draw.Src)
	case "difference":
		alt := image.NewRGBA(img.Rect)
		copy(alt.Pix, img.Pix)
		paint(alt, w.after)
		for i, v := range img.Pix {
			if i%4 != 3 {
				d := int(v) - int(alt.Pix[i])
				img.Pix[i] = byte(min(255, 8*max(d, -d)))
			}
		}
	}
	if label, ok := w.doc.GetElementById("magnification"); ok {
		label.InnerLabel().SetText(fmt.Sprintf("%d%%  /  %.1fx", w.split, w.zoom))
	}
	tw, th := 256, 256
	for tw < x {
		tw *= 2
	}
	for th < y {
		th *= 2
	}
	key := fmt.Sprintf("%s/%dx%d", previewKey, tw, th)
	cache := w.owner.Host.TextureCache()
	tex, exists := cache.Find(key, textures.TextureFilterNearest)
	if !exists {
		padded := image.NewRGBA(image.Rect(0, 0, tw, th))
		draw.Draw(padded, img.Rect, img, image.Point{}, draw.Src)
		var err error
		tex, err = cache.InsertRawTexture(key, padded.Pix, tw, th, textures.TextureFilterNearest)
		if err != nil {
			return
		}
	} else {
		tex.WritePixels(w.owner.Host.Window.GpuInstance.PrimaryDevice(), []rendering.GPUImageWriteRequest{{Region: matrix.Vec4i{0, 0, int32(x), int32(y)}, Pixels: img.Pix}})
	}
	if el.UIPanel.Background() != tex {
		el.UIPanel.SetBackground(tex)
		el.UIPanel.SetColor(matrix.ColorWhite())
	}
	el.UI.ShaderData().UVs = matrix.Vec4{0, 1 - size[1]/matrix.Float(th), size[0] / matrix.Float(tw), size[1] / matrix.Float(th)}
}
