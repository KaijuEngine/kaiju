/******************************************************************************/
/* cursor.go                                                                  */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package hid

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

type Cursor struct {
	mouse                      *Mouse
	touch                      *Touch
	stylus                     *Stylus
	pos                        matrix.Vec2
	lastPos                    matrix.Vec2
	pressure                   float32
	distance                   float32
	touchMuted, touchCancelled bool
	midpoint                   bool
	screen, position           matrix.Vec2
}

func NewCursor(mouse *Mouse, touch *Touch, stylus *Stylus) Cursor {
	return Cursor{
		mouse:  mouse,
		touch:  touch,
		stylus: stylus,
	}
}

// NavigateTouch projects a gesture into UI space without changing the raw
// contacts or the physical mouse. Only the previous UI press is cancelled.
func (c *Cursor) NavigateTouch(screen matrix.Vec2, height int, cancel bool) {
	c.touchMuted, c.touchCancelled, c.midpoint = true, cancel, true
	c.screen = screen
	c.position = matrix.Vec2{screen[0], matrix.Float(height) - screen[1]}
	c.pos = c.position
}

// EndTouchPress prevents a remaining finger from inheriting a completed press.
func (c *Cursor) EndTouchPress() {
	c.touchMuted, c.touchCancelled, c.midpoint = true, false, false
}

func (c *Cursor) ResetTouch() {
	c.touchMuted, c.touchCancelled, c.midpoint = false, false, false
}

func (c *Cursor) Moved() bool {
	return c.mouse.Moved() || !c.touchMuted && c.touch.Moved() || c.stylus.Moved() || !matrix.Vec2Approx(c.lastPos, c.pos)
}

func (c *Cursor) Pressed() bool {
	return c.mouse.Pressed(MouseButtonLeft) || !c.touchMuted && c.touch.Pressed() || c.stylus.Pressed()
}

func (c *Cursor) Held() bool {
	return c.mouse.Held(MouseButtonLeft) || !c.touchMuted && c.touch.Held() || c.stylus.Held()
}

func (c *Cursor) Released() bool {
	return c.mouse.Released(MouseButtonLeft) || !c.touchMuted && c.touch.Released() || c.stylus.Released()
}

// Cancelled ends a touch or pen gesture without activating its target.
func (c *Cursor) Cancelled() bool {
	return c.touchCancelled || !c.touchMuted && c.touch.Cancelled() || c.stylus.Cancelled
}

func (c *Cursor) Poll() {
	defer tracing.NewRegion("Cursor.Poll").End()
	c.lastPos = c.pos
	c.pos = c.Position()
	if len(c.touch.Pointers) > 0 {
		c.pressure = c.touch.Pointers[0].Pressure
	} else {
		c.pressure = c.stylus.Pressure
	}
	c.distance = c.stylus.Distance
}

func (c *Cursor) ScreenPosition() matrix.Vec2 {
	if c.midpoint {
		return c.screen
	}
	if !c.touchMuted && len(c.touch.Pointers) > 0 {
		p := c.touch.Pointer(0)
		return matrix.NewVec2(p.X, p.SY)
	} else if c.stylus.IsActive() {
		return matrix.NewVec2(c.stylus.X, c.stylus.SY)
	} else {
		return c.mouse.ScreenPosition()
	}
}

func (c *Cursor) UIPosition(uiSize, windowSize matrix.Vec2) matrix.Vec2 {
	wRatio := uiSize.X() / windowSize.X()
	hRatio := uiSize.Y() / windowSize.Y()
	var pos matrix.Vec2
	if c.midpoint {
		return matrix.Vec2{c.screen[0] * wRatio, c.screen[1] * hRatio}
	}
	if !c.touchMuted && len(c.touch.Pointers) > 0 {
		p := c.touch.Pointer(0)
		pos = matrix.Vec2{matrix.Float(p.X) * wRatio, matrix.Float(p.SY) * hRatio}
	} else if c.stylus.IsActive() {
		pos = matrix.Vec2{matrix.Float(c.stylus.X) * wRatio, matrix.Float(c.stylus.SY) * hRatio}
	} else {
		pos = c.mouse.ScreenPosition()
	}
	return pos
}

func (c *Cursor) Position() matrix.Vec2 {
	if c.midpoint {
		return c.position
	}
	if !c.touchMuted && len(c.touch.Pointers) > 0 {
		p := c.touch.Pointer(0)
		return matrix.NewVec2(p.X, p.Y)
	} else if c.stylus.IsActive() {
		return matrix.NewVec2(c.stylus.X, c.stylus.Y)
	} else {
		return c.mouse.Position()
	}
}
