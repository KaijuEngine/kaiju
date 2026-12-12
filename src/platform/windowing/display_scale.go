package windowing

import "kaijuengine.com/rendering"

// DisplayScale reports the desktop's application scale, before overrides.
func (w *Window) DisplayScale() float32 {
	if w == nil || w.displayScale <= 0 {
		return 1
	}
	return w.displayScale
}

// UIScale is the number of client pixels per logical UI pixel.
func (w *Window) UIScale() float32 {
	if w == nil || !w.automaticScaling || rendering.HasUIScaleOverride() {
		return rendering.UIScale
	}
	return w.DisplayScale()
}

// ScalePixels converts logical layout distances to client pixels.
func (w *Window) ScalePixels(px float32) float32 { return px * w.UIScale() }
