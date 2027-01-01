/******************************************************************************/
/* sprite_editor_canvas.go                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package sprite_editor

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"kaijuengine.com/localization"
	"math"
	"strconv"

	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

func (o *SpriteEditorOverlay) buildCheckerTexture() *rendering.Texture {
	const sz = 128
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	c1 := color.NRGBA{R: 34, G: 39, B: 48, A: 255}
	c2 := color.NRGBA{R: 24, G: 28, B: 35, A: 255}
	for y := 0; y < sz; y++ {
		for x := 0; x < sz; x++ {
			if ((x/8)+(y/8))%2 == 0 {
				img.SetNRGBA(x, y, c1)
			} else {
				img.SetNRGBA(x, y, c2)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	tex, err := o.host.TextureCache().InsertRawTexture(textures.GenerateUniqueTextureKey, buf.Bytes(), 0, 0, textures.TextureFilterNearest)
	if err != nil {
		return nil
	}
	return tex
}

func (o *SpriteEditorOverlay) buildSolidTexture(c color.NRGBA) *rendering.Texture {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	tex, err := o.host.TextureCache().InsertRawTexture(textures.GenerateUniqueTextureKey, buf.Bytes(), 0, 0, textures.TextureFilterNearest)
	if err != nil {
		return nil
	}
	return tex
}

func (o *SpriteEditorOverlay) toggleCanvasBg(*document.Element) {
	o.showChecker = !o.showChecker
	bg := o.el("canvasBg")
	if o.showChecker && o.checkerTex != nil {
		bg.UIPanel.SetBackground(o.checkerTex)
		bg.UIPanel.SetColor(matrix.ColorWhite())
		bg.UI.ShaderData().BorderLen = matrix.Vec2Zero()
		o.el("bgToggleBtn").InnerLabel().SetText(o.host.Messages.Label("editor.content.checker", "Checker"))
	} else if o.darkTex != nil {
		bg.UIPanel.SetBackground(o.darkTex)
		bg.UIPanel.SetColor(matrix.ColorWhite())
		bg.UI.ShaderData().BorderLen = matrix.Vec2Zero()
		o.el("bgToggleBtn").InnerLabel().SetText(o.host.Messages.Label("editor.content.dark", "Dark"))
	}
}

func (o *SpriteEditorOverlay) zoomIn(*document.Element) {
	o.setZoom(o.zoom * 1.25)
}

func (o *SpriteEditorOverlay) zoomOut(*document.Element) {
	o.setZoom(o.zoom / 1.25)
}

func (o *SpriteEditorOverlay) zoomFit(*document.Element) {
	vp := o.el("canvasViewport")
	if vp == nil {
		return
	}
	vpSize := vp.UI.Layout().PixelSize()
	if vpSize.X() <= 0 || vpSize.Y() <= 0 {
		return
	}
	tw := float32(max(1, o.img.Bounds().Dx()))
	th := float32(max(1, o.img.Bounds().Dy()))
	fit := min((vpSize.X()-48)/matrix.Float(tw), (vpSize.Y()-48)/matrix.Float(th))
	if fit <= 0 {
		fit = 1
	}
	o.pan = matrix.Vec2Zero()
	o.setZoom(float32(fit))
}

func (o *SpriteEditorOverlay) focusSprites(indices []int) {
	if len(indices) == 0 {
		return
	}
	vp := o.el("canvasViewport")
	if vp == nil {
		return
	}
	vpSize := vp.UI.Layout().PixelSize()
	if vpSize.X() <= 0 || vpSize.Y() <= 0 {
		return
	}
	minX, minY := math.MaxInt, math.MaxInt
	maxX, maxY := math.MinInt, math.MinInt
	found := false
	for _, idx := range indices {
		if idx < 0 || idx >= len(o.meta.Sprites) {
			continue
		}
		sp := o.meta.Sprites[idx]
		if sp.X < minX {
			minX = sp.X
		}
		if sp.Y < minY {
			minY = sp.Y
		}
		if sp.X+sp.Width > maxX {
			maxX = sp.X + sp.Width
		}
		if sp.Y+sp.Height > maxY {
			maxY = sp.Y + sp.Height
		}
		found = true
	}
	if !found || maxX <= minX || maxY <= minY {
		return
	}
	boxW := float32(maxX - minX)
	boxH := float32(maxY - minY)
	pad := float32(80)
	availW := max(32, vpSize.X()-matrix.Float(pad))
	availH := max(32, vpSize.Y()-matrix.Float(pad))
	zoom := matrix.Clamp(min(availW/matrix.Float(boxW), availH/matrix.Float(boxH)), 0.25, 16)

	imgW := float32(o.img.Bounds().Dx())
	imgH := float32(o.img.Bounds().Dy())
	cx := float32(minX) + boxW*0.5
	cy := float32(minY) + boxH*0.5
	o.pan = matrix.NewVec2(
		matrix.Float((imgW*0.5-cx))*zoom,
		matrix.Float((imgH*0.5-cy))*zoom,
	)
	o.setZoom(float32(zoom))
}

func (o *SpriteEditorOverlay) setZoom(z float32) {
	o.zoom = float32(matrix.Clamp(z, 0.25, 24))
	o.el("zoomLabel").InnerLabel().SetText(fmt.Sprintf("%d%%", int(math.Round(float64(o.zoom*100)))))
	o.layoutCanvas()
}

func (o *SpriteEditorOverlay) setZoomAt(z float32, anchor matrix.Vec2) {
	newZoom := matrix.Clamp(z, 0.25, 24)
	if newZoom == matrix.Float(o.zoom) {
		return
	}
	oldTx, oldTy, _, _ := o.texRectInViewport()
	u := (anchor.X() - matrix.Float(oldTx)) / matrix.Float(o.zoom)
	v := (anchor.Y() - matrix.Float(oldTy)) / matrix.Float(o.zoom)

	vp := o.el("canvasViewport")
	vpSize := vp.UI.Layout().PixelSize()
	newW := matrix.Float(o.img.Bounds().Dx()) * newZoom
	newH := matrix.Float(o.img.Bounds().Dy()) * newZoom
	newTx := anchor.X() - u*newZoom
	newTy := anchor.Y() - v*newZoom
	o.pan = matrix.NewVec2(
		newTx-(vpSize.X()-newW)*0.5,
		newTy-(vpSize.Y()-newH)*0.5,
	)
	o.setZoom(float32(newZoom))
}

func (o *SpriteEditorOverlay) texRectInViewport() (x, y, w, h float32) {
	vp := o.el("canvasViewport")
	vpSize := vp.UI.Layout().PixelSize()
	w = float32(o.img.Bounds().Dx()) * o.zoom
	h = float32(o.img.Bounds().Dy()) * o.zoom
	x = float32((vpSize.X()-matrix.Float(w))*0.5 + o.pan.X())
	y = float32((vpSize.Y()-matrix.Float(h))*0.5 + o.pan.Y())
	return x, y, w, h
}

func (o *SpriteEditorOverlay) layoutCanvas() {
	if o.closed || o.doc == nil {
		return
	}
	tx, ty, tw, th := o.texRectInViewport()
	bg := o.el("canvasBg")
	bg.UI.Layout().Scale(tw, th)
	bg.UI.Layout().SetOffset(tx, ty)

	ct := o.el("canvasTex")
	ct.UI.Layout().Scale(tw, th)
	ct.UI.Layout().SetOffset(tx, ty)

	showBoxes := o.tab == TabSprites || o.tab == TabAnimations
	o.el("spriteOverlay").UI.SetVisibility(showBoxes)
	if showBoxes {
		o.overlayDirty = true
	}

	// Zero-width borders sit on the source edges, ready for the first drag.
	for _, g := range o.sliceGuides(tx, ty) {
		line := o.el("sliceLine" + g.side).UI
		handle := o.el("sliceHandle" + g.side).UI
		line.SetVisibility(o.tab == TabNineSlice)
		handle.SetVisibility(o.tab == TabNineSlice)
		if o.tab != TabNineSlice {
			continue
		}
		line.Layout().Scale(g.w, g.h)
		line.Layout().SetOffset(g.x-g.w/2, g.y-g.h/2)
		w, h := float32(24), float32(10)
		if g.vertical() {
			w, h = h, w
		}
		handle.Layout().Scale(w, h)
		handle.Layout().SetOffset(g.x-w/2, g.y-h/2)
	}
}

// renderSpriteOverlay rasterizes all visible sprite boxes and the active marquee
// into a single viewport-sized RGBA texture updated in place via WritePixels.
// This keeps rendering O(visible pixels) with 1 UI draw call regardless of sprite count.
func (o *SpriteEditorOverlay) renderSpriteOverlay() {
	if o.closed || o.doc == nil {
		return
	}
	vp := o.el("canvasViewport")
	if vp == nil {
		return
	}
	vpSize := vp.UI.Layout().PixelSize()
	w := int(math.Round(float64(vpSize.X())))
	h := int(math.Round(float64(vpSize.Y())))
	if w <= 0 || h <= 0 {
		return
	}
	needCreate := o.overlayTex == nil || o.overlayW != w || o.overlayH != h
	if needCreate {
		o.overlayW = w
		o.overlayH = h
		o.overlayPix = make([]byte, w*h*4)
	} else {
		clear(o.overlayPix)
	}

	tx, ty, _, _ := o.texRectInViewport()
	unselectedBorder := color.NRGBA{R: 79, G: 195, B: 247, A: 235} // #4FC3F7
	unselectedFill := color.NRGBA{R: 79, G: 195, B: 247, A: 24}
	selectedBorder := color.NRGBA{R: 255, G: 72, B: 88, A: 255} // --hot (#FF4858)
	selectedFill := color.NRGBA{R: 255, G: 72, B: 88, A: 54}

	// Draw unselected boxes first, then selected boxes on top so selection stays crisp.
	for pass := 0; pass < 2; pass++ {
		wantSel := pass == 1
		for i, sp := range o.meta.Sprites {
			isSel := o.multiSelected[i]
			if isSel != wantSel {
				continue
			}
			x0 := int(math.Floor(float64(tx + float32(sp.X)*o.zoom)))
			y0 := int(math.Floor(float64(ty + float32(sp.Y)*o.zoom)))
			x1 := int(math.Ceil(float64(tx + float32(sp.X+sp.Width)*o.zoom)))
			y1 := int(math.Ceil(float64(ty + float32(sp.Y+sp.Height)*o.zoom)))
			if x1 <= 0 || y1 <= 0 || x0 >= w || y0 >= h {
				continue
			}
			if isSel {
				drawOverlayBox(o.overlayPix, w, h, x0, y0, x1, y1, 2, selectedBorder, selectedFill)
			} else {
				drawOverlayBox(o.overlayPix, w, h, x0, y0, x1, y1, 1, unselectedBorder, unselectedFill)
			}
		}
	}

	// Draw live marquee drag box on top if active.
	if o.dragMode == "marquee" || o.dragMode == "marqueeSelect" || o.dragMode == "marqueeDeselect" {
		mx0, mx1 := min(o.marqueeStartPx[0], o.marqueeCurPx[0]), max(o.marqueeStartPx[0], o.marqueeCurPx[0])
		my0, my1 := min(o.marqueeStartPx[1], o.marqueeCurPx[1]), max(o.marqueeStartPx[1], o.marqueeCurPx[1])
		if mx1-mx0 >= 1 || my1-my0 >= 1 {
			sx0 := int(math.Floor(float64(tx + float32(mx0)*o.zoom)))
			sy0 := int(math.Floor(float64(ty + float32(my0)*o.zoom)))
			sx1 := int(math.Ceil(float64(tx + float32(mx1)*o.zoom)))
			sy1 := int(math.Ceil(float64(ty + float32(my1)*o.zoom)))
			var mb, mf color.NRGBA
			switch o.dragMode {
			case "marqueeSelect":
				mb = color.NRGBA{R: 79, G: 195, B: 247, A: 255}
				mf = color.NRGBA{R: 79, G: 195, B: 247, A: 48}
			case "marqueeDeselect":
				mb = color.NRGBA{R: 255, G: 193, B: 7, A: 255}
				mf = color.NRGBA{R: 255, G: 193, B: 7, A: 48}
			default:
				mb = color.NRGBA{R: 255, G: 72, B: 88, A: 255}
				mf = color.NRGBA{R: 255, G: 72, B: 88, A: 48}
			}
			drawOverlayBox(o.overlayPix, w, h, sx0, sy0, sx1, sy1, 1, mb, mf)
		}
	}

	pixSnapshot := append([]byte(nil), o.overlayPix...)
	if needCreate {
		tex, err := rendering.NewTextureFromMemory(textures.GenerateUniqueTextureKey, pixSnapshot, w, h, textures.TextureFilterNearest)
		if err != nil {
			return
		}
		o.overlayTex = tex
		o.host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			tex.DelayedCreate(device)
		})
		ov := o.el("spriteOverlay")
		ov.UIPanel.SetBackground(tex)
		ov.UIPanel.SetColor(matrix.ColorWhite())
		ov.UI.ShaderData().BorderLen = matrix.Vec2Zero()
	} else {
		tex := o.overlayTex
		o.host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			tex.WritePixels(device, []rendering.GPUImageWriteRequest{{
				Region: matrix.Vec4i{0, 0, int32(w), int32(h)},
				Pixels: pixSnapshot,
			}})
		})
	}
	o.overlayDirty = false
}

func drawOverlayBox(pix []byte, w, h, x0, y0, x1, y1, thickness int, border, fill color.NRGBA) {
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	cx0 := max(0, x0)
	cy0 := max(0, y0)
	cx1 := min(w, x1)
	cy1 := min(h, y1)
	if cx0 >= cx1 || cy0 >= cy1 {
		return
	}
	// Fill interior
	if fill.A > 0 {
		ix0 := max(cx0, x0+thickness)
		iy0 := max(cy0, y0+thickness)
		ix1 := min(cx1, x1-thickness)
		iy1 := min(cy1, y1-thickness)
		for y := iy0; y < iy1; y++ {
			off := (y*w + ix0) * 4
			for x := ix0; x < ix1; x++ {
				pix[off] = fill.R
				pix[off+1] = fill.G
				pix[off+2] = fill.B
				pix[off+3] = fill.A
				off += 4
			}
		}
	}
	// Top & bottom borders
	for t := 0; t < thickness; t++ {
		if ty := y0 + t; ty >= 0 && ty < h {
			off := (ty*w + cx0) * 4
			for x := cx0; x < cx1; x++ {
				pix[off] = border.R
				pix[off+1] = border.G
				pix[off+2] = border.B
				pix[off+3] = border.A
				off += 4
			}
		}
		if by := y1 - 1 - t; by >= 0 && by < h {
			off := (by*w + cx0) * 4
			for x := cx0; x < cx1; x++ {
				pix[off] = border.R
				pix[off+1] = border.G
				pix[off+2] = border.B
				pix[off+3] = border.A
				off += 4
			}
		}
	}
	// Left & right borders
	for t := 0; t < thickness; t++ {
		if lx := x0 + t; lx >= 0 && lx < w {
			for y := cy0; y < cy1; y++ {
				off := (y*w + lx) * 4
				pix[off] = border.R
				pix[off+1] = border.G
				pix[off+2] = border.B
				pix[off+3] = border.A
			}
		}
		if rx := x1 - 1 - t; rx >= 0 && rx < w {
			for y := cy0; y < cy1; y++ {
				off := (y*w + rx) * 4
				pix[off] = border.R
				pix[off+1] = border.G
				pix[off+2] = border.B
				pix[off+3] = border.A
			}
		}
	}
}

func (o *SpriteEditorOverlay) update(deltaTime float64) {
	if o.closed || o.doc == nil {
		return
	}
	if o.tab == TabAnimations && o.animPlaying {
		o.animElapsed += deltaTime
		o.refreshAnimPreviewFrame(false)
	}
	o.handleCanvasPointer()
	if o.overlayDirty && (o.tab == TabSprites || o.tab == TabAnimations) {
		o.renderSpriteOverlay()
	}
}

func (o *SpriteEditorOverlay) viewportLocalPointer() (matrix.Vec2, bool) {
	vp := o.el("canvasViewport")
	if vp == nil {
		return matrix.Vec2Zero(), false
	}
	mp := o.host.Window.NavigationPosition()
	vx, vy, vw, vh := vp.UI.ScreenBounds()
	local := matrix.NewVec2(mp.X()-matrix.Float(vx), mp.Y()-matrix.Float(vy))
	inside := local.X() >= 0 && local.Y() >= 0 && local.X() <= matrix.Float(vw) && local.Y() <= matrix.Float(vh)
	return local, inside
}

func (o *SpriteEditorOverlay) screenToTexPixel(local matrix.Vec2) (int, int) {
	tx, ty, _, _ := o.texRectInViewport()
	px := int(math.Floor(float64((local.X() - matrix.Float(tx)) / matrix.Float(o.zoom))))
	py := int(math.Floor(float64((local.Y() - matrix.Float(ty)) / matrix.Float(o.zoom))))
	return px, py
}

func (o *SpriteEditorOverlay) handleCanvasPointer() {
	m := &o.host.Window.Mouse
	local, inside := o.viewportLocalPointer()

	if o.sliceDrag != nil {
		if m.Held(hid.MouseButtonLeft) || m.Released(hid.MouseButtonLeft) {
			o.dragSliceGuide(local)
		}
		if !m.Held(hid.MouseButtonLeft) {
			o.finishSliceDrag(m.Released(hid.MouseButtonLeft))
		}
		return
	}

	if o.dragMode == "" {
		if g, ok := o.host.Window.Navigation.Take(o, inside); ok {
			if g.Scale != 1 {
				o.setZoomAt(o.zoom*float32(g.Scale), g.BeforePan(local))
			}
			o.pan.AddAssign(g.Pan)
			o.layoutCanvas()
		}
	}
	// Scroll wheel zoom toward the mouse cursor inside canvas viewport.
	if inside && m.Scrolled() {
		if m.Scroll().Y() > 0 {
			o.setZoomAt(o.zoom*1.15, local)
		} else if m.Scroll().Y() < 0 {
			o.setZoomAt(o.zoom/1.15, local)
		}
	}

	// Pan with right or middle mouse drag.
	if o.dragMode == "" && inside && (m.ButtonState(hid.MouseButtonRight) == hid.MousePress ||
		m.ButtonState(hid.MouseButtonMiddle) == hid.MousePress) {
		o.dragMode = "pan"
		o.dragStart = local
		o.dragStartPan = o.pan
		return
	}
	if o.dragMode == "pan" {
		if m.Held(hid.MouseButtonRight) || m.Held(hid.MouseButtonMiddle) {
			o.pan = o.dragStartPan.Add(local.Subtract(o.dragStart))
			o.layoutCanvas()
		} else {
			o.dragMode = ""
		}
		return
	}

	// Left-click start inside viewport.
	if o.dragMode == "" && inside && m.Pressed(hid.MouseButtonLeft) {
		if o.eyedropperOn {
			px, py := o.screenToTexPixel(local)
			b := o.img.Bounds()
			if px >= 0 && py >= 0 && px < b.Dx() && py < b.Dy() {
				o.bgColor = o.img.NRGBAAt(px, py)
				o.updateBgSwatch()
				o.eyedropperOn = false
				o.updateCanvasHint()
				o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.picked", "Picked background color {color}", localization.Args{"color": fmt.Sprintf("#%02X%02X%02X", o.bgColor.R, o.bgColor.G, o.bgColor.B)}))
			}
			return
		}
		if o.tab == TabNineSlice {
			if hit := o.hitTestSliceGuide(local); hit != "" && !m.Released(hid.MouseButtonLeft) {
				ns := o.currentSlice()
				if !ns.HasBorders() {
					ns = o.sliceOptions()
				}
				o.sliceDrag = &sliceDrag{start: ns, current: ns}
				o.dragMode = hit
				o.dragStart = local
				return
			}
		}
		if o.tab == TabSprites || o.tab == TabAnimations {
			px, py := o.screenToTexPixel(local)
			b := o.img.Bounds()
			clampedX := max(0, min(b.Dx()-1, px))
			clampedY := max(0, min(b.Dy()-1, py))
			hitIdx := o.spriteIndexAtPixel(px, py)
			kb := &o.host.Window.Keyboard
			if m.Released(hid.MouseButtonLeft) {
				if hitIdx >= 0 {
					o.selectSpriteIndex(hitIdx, kb.HasShift(), kb.HasCtrlOrMeta())
				}
				return
			}
			o.pressedBoxIdx = hitIdx
			if kb.HasCtrlOrMeta() {
				o.dragMode = "marqueeDeselect"
				o.marqueeStartPx = [2]int{clampedX, clampedY}
				o.marqueeCurPx = [2]int{clampedX, clampedY}
				return
			}
			if kb.HasShift() {
				o.dragMode = "marqueeSelect"
				o.marqueeStartPx = [2]int{clampedX, clampedY}
				o.marqueeCurPx = [2]int{clampedX, clampedY}
				return
			}
			if hitIdx >= 0 {
				o.selectSpriteIndex(hitIdx, false, false)
				return
			}
			if o.tab == TabSprites {
				o.dragMode = "marquee"
				o.marqueeStartPx = [2]int{clampedX, clampedY}
				o.marqueeCurPx = [2]int{clampedX, clampedY}
				return
			}
		}
	}

	// Active manual sprite box draw, Shift+drag select, or Ctrl+drag deselect.
	if o.dragMode == "marquee" || o.dragMode == "marqueeSelect" || o.dragMode == "marqueeDeselect" {
		mode := o.dragMode
		px, py := o.screenToTexPixel(local)
		b := o.img.Bounds()
		px = max(0, min(b.Dx(), px))
		py = max(0, min(b.Dy(), py))
		dx := px - o.marqueeCurPx[0]
		dy := py - o.marqueeCurPx[1]
		if dx != 0 || dy != 0 {
			if o.host.Window.Keyboard.KeyHeld(hid.KeyboardKeySpace) {
				// Shift the entire marquee box with mouse motion (Photoshop/Affinity style),
				// clamped so the box preserves its exact dimensions at image edges.
				minX := min(o.marqueeStartPx[0], o.marqueeCurPx[0])
				maxX := max(o.marqueeStartPx[0], o.marqueeCurPx[0])
				minY := min(o.marqueeStartPx[1], o.marqueeCurPx[1])
				maxY := max(o.marqueeStartPx[1], o.marqueeCurPx[1])
				dx = max(-minX, min(b.Dx()-maxX, dx))
				dy = max(-minY, min(b.Dy()-maxY, dy))
				o.marqueeStartPx[0] += dx
				o.marqueeStartPx[1] += dy
				o.marqueeCurPx[0] += dx
				o.marqueeCurPx[1] += dy
			} else {
				o.marqueeCurPx = [2]int{px, py}
			}
			o.overlayDirty = true
		}
		x0, x1 := min(o.marqueeStartPx[0], o.marqueeCurPx[0]), max(o.marqueeStartPx[0], o.marqueeCurPx[0])
		y0, y1 := min(o.marqueeStartPx[1], o.marqueeCurPx[1]), max(o.marqueeStartPx[1], o.marqueeCurPx[1])
		if m.Held(hid.MouseButtonLeft) {
			o.updateMarqueeDimTags(x0, y0, x1, y1)
		} else {
			o.hideMarqueeDimTags()
			o.dragMode = ""
			o.overlayDirty = true
			dragged := x1-x0 >= 2 || y1-y0 >= 2
			switch mode {
			case "marqueeSelect":
				if dragged {
					o.selectSpritesInRect(image.Rect(x0, y0, max(x0+1, x1), max(y0+1, y1)))
				} else if o.pressedBoxIdx >= 0 {
					o.selectSpriteIndex(o.pressedBoxIdx, true, false)
				}
			case "marqueeDeselect":
				if dragged {
					o.deselectSpritesInRect(image.Rect(x0, y0, max(x0+1, x1), max(y0+1, y1)))
				} else if o.pressedBoxIdx >= 0 {
					o.selectSpriteIndex(o.pressedBoxIdx, false, true)
				}
			default:
				if x1-x0 >= 2 && y1-y0 >= 2 {
					o.addManualSprite(x0, y0, x1-x0, y1-y0)
				}
			}
			o.pressedBoxIdx = -1
		}
	}
}

func (o *SpriteEditorOverlay) updateMarqueeDimTags(x0, y0, x1, y1 int) {
	bw, bh := x1-x0, y1-y0
	if bw < 1 && bh < 1 {
		o.hideMarqueeDimTags()
		return
	}
	tx, ty, _, _ := o.texRectInViewport()
	vpSize := o.el("canvasViewport").UI.Layout().PixelSize()
	sx0 := tx + float32(x0)*o.zoom
	sy0 := ty + float32(y0)*o.zoom
	sx1 := tx + float32(x1)*o.zoom
	sy1 := ty + float32(y1)*o.zoom

	wTag := o.el("marqueeWidthTag")
	wTag.InnerLabel().SetText(strconv.Itoa(bw))
	wTag.UI.Show()
	wSize := wTag.UI.Layout().PixelSize()
	wx := matrix.Clamp((matrix.Float(sx0+sx1)-wSize.X())*0.5, 4, max(4, vpSize.X()-wSize.X()-4))
	wy := matrix.Float(sy0) - wSize.Y() - 4
	if wy < 4 {
		wy = min(vpSize.Y()-wSize.Y()-4, matrix.Float(sy1+4))
	}
	wTag.UI.Layout().SetOffset(float32(wx), float32(wy))

	hTag := o.el("marqueeHeightTag")
	hTag.InnerLabel().SetText(strconv.Itoa(bh))
	hTag.UI.Show()
	hSize := hTag.UI.Layout().PixelSize()
	hx := sx1 + 4
	if matrix.Float(hx)+hSize.X() > vpSize.X()-4 {
		hx = float32(max(4, matrix.Float(sx0)-hSize.X()-4))
	}
	hy := matrix.Clamp((matrix.Float(sy0+sy1)-hSize.Y())*0.5, 4, max(4, vpSize.Y()-hSize.Y()-4))
	hTag.UI.Layout().SetOffset(hx, float32(hy))
}

func (o *SpriteEditorOverlay) hideMarqueeDimTags() {
	if el := o.el("marqueeWidthTag"); el != nil {
		el.UI.Hide()
	}
	if el := o.el("marqueeHeightTag"); el != nil {
		el.UI.Hide()
	}
}

func (o *SpriteEditorOverlay) deselectSpritesInRect(sel image.Rectangle) {
	var toRemove []int
	for i, sp := range o.meta.Sprites {
		if !o.multiSelected[i] {
			continue
		}
		r := image.Rect(sp.X, sp.Y, sp.X+sp.Width, sp.Y+sp.Height)
		if r.Overlaps(sel) {
			toRemove = append(toRemove, i)
		}
	}
	if len(toRemove) > 0 {
		o.pushUndo(o.host.Messages.Label("editor.content.sprite.deselect", "deselect sprites"))
		for _, i := range toRemove {
			delete(o.multiSelected, i)
		}
		if !o.multiSelected[o.selectedSprite] {
			o.selectedSprite = o.firstSelectedSprite()
		}
		o.refreshSpriteSelectionUI()
		o.overlayDirty = true
		o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.deselected", "Sprites deselected: {count} · Remaining: {total}", localization.Args{"count": len(toRemove), "total": len(o.multiSelected)}))
	}
}

func (o *SpriteEditorOverlay) selectSpritesInRect(sel image.Rectangle) {
	var toAdd []int
	for i, sp := range o.meta.Sprites {
		r := image.Rect(sp.X, sp.Y, sp.X+sp.Width, sp.Y+sp.Height)
		if r.Overlaps(sel) && !o.multiSelected[i] {
			toAdd = append(toAdd, i)
		}
	}
	if len(toAdd) > 0 {
		o.pushUndo(o.host.Messages.Label("editor.content.sprite.select", "select sprites"))
		for _, i := range toAdd {
			o.multiSelected[i] = true
		}
		o.selectedSprite = toAdd[0]
		o.ensureSelectedSpritePage()
		o.refreshSpriteSelectionUI()
		o.overlayDirty = true
		o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.selected", "Sprites selected: {count} · Total: {total}", localization.Args{"count": len(toAdd), "total": len(o.multiSelected)}))
	}
}

// Keep the live preview separate from metadata until the pointer is released.
type sliceDrag struct {
	start, current textures.NineSlice
}

type sliceGuide struct {
	side       string
	x, y, w, h float32 // Center and dimensions in canvas pixels.
}

func (g sliceGuide) vertical() bool { return g.side == "Left" || g.side == "Right" }

func (o *SpriteEditorOverlay) sliceGuides(tx, ty float32) [4]sliceGuide {
	b := o.activeNineSliceBounds()
	ns := o.currentSlice()
	x := tx + float32(b.Min.X)*o.zoom
	y := ty + float32(b.Min.Y)*o.zoom
	w, h := float32(b.Dx())*o.zoom, float32(b.Dy())*o.zoom
	return [4]sliceGuide{
		{"Left", x + float32(ns.Left)*o.zoom, y + h/2, 2, h},
		{"Right", x + w - float32(ns.Right)*o.zoom, y + h/2, 2, h},
		{"Top", x + w/2, y + float32(ns.Top)*o.zoom, w, 2},
		{"Bottom", x + w/2, y + h - float32(ns.Bottom)*o.zoom, w, 2},
	}
}

func (o *SpriteEditorOverlay) hitTestSliceGuide(local matrix.Vec2) string {
	tx, ty, _, _ := o.texRectInViewport()
	best, hit := float32(7), ""
	for _, g := range o.sliceGuides(tx, ty) {
		along, across, length := float32(local.X())-g.x, float32(local.Y())-g.y, g.w
		if g.vertical() {
			along, across, length = across, along, g.h
		}
		if matrix.Abs(along) > max(length/2+7, 12) {
			continue
		}
		// At a crossing take the closest line. If opposing guides coincide,
		// grab from the corresponding side to separate them again.
		distance := matrix.Abs(across)
		if distance < best || distance == best && (hit == "" || across > 0) {
			best, hit = distance, "slice"+g.side
		}
	}
	return hit
}

func (o *SpriteEditorOverlay) dragSliceGuide(local matrix.Vec2) {
	// Round the total displacement so grabbing off-center doesn't move the
	// guide on press or accumulate rounding errors at fractional zoom.
	delta := local.Subtract(o.dragStart)
	dx := int(matrix.Round(delta.X() / matrix.Float(o.zoom)))
	dy := int(matrix.Round(delta.Y() / matrix.Float(o.zoom)))
	b := o.activeNineSliceBounds()
	ns := o.sliceDrag.start
	switch o.dragMode {
	case "sliceLeft":
		ns.Left = max(0, min(b.Dx()-ns.Right, ns.Left+dx))
	case "sliceRight":
		ns.Right = max(0, min(b.Dx()-ns.Left, ns.Right-dx))
	case "sliceTop":
		ns.Top = max(0, min(b.Dy()-ns.Bottom, ns.Top+dy))
	case "sliceBottom":
		ns.Bottom = max(0, min(b.Dy()-ns.Top, ns.Bottom-dy))
	}
	if ns == o.sliceDrag.current {
		return
	}
	o.sliceDrag.current = ns
	o.syncSliceBorders(ns)
	o.layoutCanvas()
	o.updateNineSlicePreview()
}

func (o *SpriteEditorOverlay) finishSliceDrag(commit bool) {
	drag := o.sliceDrag
	o.sliceDrag = nil
	o.dragMode = ""
	if drag.start == drag.current {
		return
	}
	if commit {
		o.pushUndo(o.host.Messages.Label("editor.content.sprite.drag", "drag nine-slice"))
		ptr := o.activeNineSlicePtr()
		if drag.current.HasBorders() {
			*ptr = drag.current.Clone()
			o.setStatus(o.host.Messages.Label("editor.content.nineSliceBordersUpdated", "Nine-slice borders updated"))
		} else {
			*ptr = nil
			o.setStatus(o.host.Messages.Label("editor.content.nineSliceBordersCleared", "Nine-slice borders cleared"))
		}
	} else {
		o.layoutCanvas()
		o.refreshNineSliceUI()
		o.setStatus(o.host.Messages.Label("editor.content.canceledBorderAdjustment", "Canceled border adjustment"))
	}
}

func (o *SpriteEditorOverlay) spriteIndexAtPixel(px, py int) int {
	for i := len(o.meta.Sprites) - 1; i >= 0; i-- {
		sp := o.meta.Sprites[i]
		if px >= sp.X && px < sp.X+sp.Width && py >= sp.Y && py < sp.Y+sp.Height {
			return i
		}
	}
	return -1
}

func (o *SpriteEditorOverlay) addManualSprite(x, y, w, h int) {
	prefix := sanitizePrefix(o.config.TextureName)
	used := make(map[string]bool, len(o.meta.Sprites))
	for _, sp := range o.meta.Sprites {
		used[sp.Key] = true
	}
	name := ""
	for i := len(o.meta.Sprites); ; i++ {
		cand := fmt.Sprintf("%s_%d", prefix, i)
		if !used[cand] {
			name = cand
			break
		}
	}
	o.pushUndo(o.host.Messages.Label("editor.content.sprite.add", "add sprite"))
	o.meta.IsSprite = true
	o.el("isSpriteCheck").UI.ToCheckbox().SetCheckedWithoutEvent(true)
	sp := textures.SpriteRect{
		Key:    name,
		Name:   name,
		X:      x,
		Y:      y,
		Width:  w,
		Height: h,
	}
	idx := len(o.meta.Sprites)
	o.meta.Sprites = append(o.meta.Sprites, sp)
	o.selectSingleSprite(idx)
	o.spritePage = idx / spriteListPageSize
	o.rebuildSpriteList()
	o.overlayDirty = true
	o.setStatus(o.host.Messages.FormatLabel("editor.content.sprite.added", "Added sprite {name} ({size})", localization.Args{"name": fmt.Sprintf("%q", name), "size": fmt.Sprintf("%dx%d", w, h)}))
}
