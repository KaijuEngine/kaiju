/******************************************************************************/
/* presentation.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package cameras

import "kaijuengine.com/matrix"

// Presentation is copied into each render snapshot. A zero value uses the
// entire render target and leaves the renderer's sampling policy unchanged.
type Presentation struct {
	Target       matrix.Vec2
	Area         matrix.Vec4
	SpritePPU    matrix.Float
	PixelPerfect bool
}

// SetViewportLayout resolves world extents and presentation on a resize,
// including while the simulation is paused. Only resolved values are copied
// to render snapshots.
func (c *StandardCamera) SetViewportLayout(layout func(float32, float32) (float32, float32, Presentation)) {
	c.viewportLayout = layout
	c.ViewportChanged(c.viewWidth, c.viewHeight)
}

func PresentationFor(camera any) Presentation {
	switch c := camera.(type) {
	case *StandardCamera:
		if c != nil {
			return c.presentation
		}
	case *SnapshotCamera:
		if c != nil {
			return c.presentation
		}
	case *Container:
		if c != nil {
			return PresentationFor(c.Camera)
		}
	}
	return Presentation{}
}

// SpritePixelsPerUnit returns zero when this camera draws continuous positions.
func SpritePixelsPerUnit(camera any) matrix.Float {
	return PresentationFor(camera).SpritePPU
}
