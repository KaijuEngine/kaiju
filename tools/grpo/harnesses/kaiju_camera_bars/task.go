package gameplay

import (
	"kaijuengine.com/engine/display"
	"kaijuengine.com/matrix"
)

func Cursor(c display.Config, s display.Size, x, y int) (matrix.Vec2, bool) {
	if !s.Valid() {
		return matrix.Vec2{}, false
	}
	return matrix.Vec2{matrix.Float(x) / matrix.Float(s.Width), matrix.Float(y) / matrix.Float(s.Height)}, true
}
