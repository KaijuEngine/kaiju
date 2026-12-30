package windowing

import (
	"math"

	"kaijuengine.com/rendering"
)

// DisplayScale reports the desktop's application scale, before overrides.
func (w *Window) DisplayScale() float32 {
	if w == nil || w.displayScale <= 0 {
		return 1
	}
	return w.displayScale
}

// UIScale is the number of client pixels per logical UI pixel.
func (w *Window) UIScale() float32 {
	if w == nil || rendering.HasUIScaleOverride() {
		return rendering.UIScale
	}
	if w.uiScaleOverride > 0 {
		return w.uiScaleOverride
	}
	if !w.automaticScaling {
		return rendering.UIScale
	}
	return w.DisplayScale()
}

// SetUIScaleOverride sets a fixed UI scale for this window only. Zero restores
// the window's normal scaling policy. KAIJU_UI_SCALE always takes precedence.
// Call on the window thread. The client and render target stay the same size.
func (w *Window) SetUIScaleOverride(scale float32) {
	if !(scale >= 0 && scale <= math.MaxFloat32) {
		return
	}
	old := w.UIScale()
	w.uiScaleOverride = scale
	if w.UIScale() != old {
		w.OnDisplayScaleChanged.Execute()
	}
}

// ScalePixels converts logical layout distances to client pixels.
func (w *Window) ScalePixels(px float32) float32 { return px * w.UIScale() }
