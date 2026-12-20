/******************************************************************************/
/* view.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package texture_preview

import (
	"math"

	"kaijuengine.com/matrix"
)

const (
	// WheelZoomFactor matches UI Studio's mouse-wheel zoom sensitivity.
	WheelZoomFactor = float32(1.15)
	maxWheelSteps   = float32(4.0)
	minMaxZoom      = float32(16.0) // 1600%
	fitPaddingPx    = float32(32.0)
	fitEpsilon      = float32(1e-5)
)

type viewState struct {
	viewportW float32
	viewportH float32
	texW      float32
	texH      float32
	padding   float32
	zoom      float32
	fitZoom   float32
	pan       matrix.Vec2
	atFit     bool
}

func (v *viewState) minZoom() float32 {
	return v.fitZoom
}

func (v *viewState) maxZoom() float32 {
	return max(minMaxZoom, v.fitZoom)
}

func (v *viewState) computeFitZoom() float32 {
	if v.viewportW <= 0 || v.viewportH <= 0 || v.texW <= 0 || v.texH <= 0 {
		return 0
	}
	availW := v.viewportW - v.padding*2
	availH := v.viewportH - v.padding*2
	if availW <= 0 {
		availW = v.viewportW
	}
	if availH <= 0 {
		availH = v.viewportH
	}
	return min(availW/v.texW, availH/v.texH)
}

func (v *viewState) SetViewport(w, h, padding float32) bool {
	if w == v.viewportW && h == v.viewportH && padding == v.padding {
		return false
	}
	v.viewportW = w
	v.viewportH = h
	v.padding = padding
	v.fitZoom = v.computeFitZoom()
	if v.fitZoom <= 0 {
		return true
	}
	if v.atFit || v.zoom <= 0 {
		v.zoom = v.fitZoom
		v.pan = matrix.Vec2Zero()
		v.atFit = true
		return true
	}
	v.zoom = float32(matrix.Clamp(v.zoom, v.minZoom(), v.maxZoom()))
	v.pan = v.clampPan(v.pan, v.zoom)
	v.atFit = matrix.Abs(v.zoom-v.fitZoom) <= fitEpsilon && v.pan.X() == 0 && v.pan.Y() == 0
	return true
}

func (v *viewState) SetTextureSize(w, h float32) {
	v.texW = w
	v.texH = h
	v.Fit()
}

func (v *viewState) Fit() {
	v.fitZoom = v.computeFitZoom()
	if v.fitZoom <= 0 {
		v.zoom = 0
		v.pan = matrix.Vec2Zero()
		v.atFit = true
		return
	}
	v.zoom = v.fitZoom
	v.pan = matrix.Vec2Zero()
	v.atFit = true
}

func (v *viewState) ImageRect() (x, y, w, h float32) {
	w = v.texW * v.zoom
	h = v.texH * v.zoom
	x = float32(matrix.Float((v.viewportW-w)*0.5) + v.pan.X())
	y = float32(matrix.Float((v.viewportH-h)*0.5) + v.pan.Y())
	return x, y, w, h
}

func (v *viewState) clampPan(pan matrix.Vec2, zoom float32) matrix.Vec2 {
	w := v.texW * zoom
	h := v.texH * zoom
	maxX := max(float32(0), (w-v.viewportW)*0.5)
	maxY := max(float32(0), (h-v.viewportH)*0.5)
	return matrix.NewVec2(
		matrix.Clamp(pan.X(), matrix.Float(-maxX), matrix.Float(maxX)),
		matrix.Clamp(pan.Y(), matrix.Float(-maxY), matrix.Float(maxY)),
	)
}

func (v *viewState) ZoomWheel(scrollY float32, anchor matrix.Vec2) bool {
	if scrollY == 0 || v.fitZoom <= 0 || v.zoom <= 0 {
		return false
	}
	steps := matrix.Clamp(scrollY, -maxWheelSteps, maxWheelSteps)
	factor := matrix.Pow(matrix.Float(WheelZoomFactor), matrix.Float(steps))
	return v.ZoomAt(v.zoom*float32(factor), anchor)
}

func (v *viewState) ZoomAt(newZoom float32, anchor matrix.Vec2) bool {
	if v.fitZoom <= 0 || v.zoom <= 0 {
		return false
	}
	clamped := matrix.Clamp(newZoom, v.minZoom(), v.maxZoom())
	oldX, oldY, _, _ := v.ImageRect()
	u := (anchor.X() - matrix.Float(oldX)) / matrix.Float(v.zoom)
	vv := (anchor.Y() - matrix.Float(oldY)) / matrix.Float(v.zoom)

	newW := matrix.Float(v.texW) * clamped
	newH := matrix.Float(v.texH) * clamped
	newX := anchor.X() - u*clamped
	newY := anchor.Y() - vv*clamped
	rawPan := matrix.NewVec2(
		newX-(matrix.Float(v.viewportW)-newW)*0.5,
		newY-(matrix.Float(v.viewportH)-newH)*0.5,
	)
	newPan := v.clampPan(rawPan, float32(clamped))
	changed := clamped != matrix.Float(v.zoom) || newPan != v.pan
	v.zoom = float32(clamped)
	v.pan = newPan
	v.atFit = matrix.Abs(v.zoom-v.fitZoom) <= fitEpsilon && v.pan.X() == 0 && v.pan.Y() == 0
	return changed
}

func (v *viewState) PanBy(delta matrix.Vec2) bool {
	if v.fitZoom <= 0 || v.zoom <= 0 {
		return false
	}
	next := v.clampPan(v.pan.Add(delta), v.zoom)
	if next == v.pan {
		return false
	}
	v.pan = next
	v.atFit = matrix.Abs(v.zoom-v.fitZoom) <= fitEpsilon && v.pan.X() == 0 && v.pan.Y() == 0
	return true
}

func (v *viewState) ZoomPercent() int {
	if v.zoom <= 0 {
		return 0
	}
	return int(math.Round(float64(v.zoom * 100)))
}
