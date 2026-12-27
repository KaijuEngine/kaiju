package common_workspace

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// PanelEdge identifies the moving edge, in screen coordinates.
type PanelEdge int

const (
	PanelRight PanelEdge = iota + 1
	PanelLeft
	PanelTop
	PanelBottom
)

// PanelResize tracks one divider from its UI down event until mouse release,
// even when the pointer moves outside the handle. Sizes are in logical pixels.
type PanelResize struct {
	edge  PanelEdge
	start matrix.Vec2
	size  int
}

func (r *PanelResize) Begin(edge PanelEdge, mouse *hid.Mouse, size int) {
	*r = PanelResize{edge: edge, start: mouse.ScreenPosition(), size: size}
}

func (r PanelResize) Edge() PanelEdge { return r.edge }

func (r *PanelResize) Cancel() { *r = PanelResize{} }

// Update measures from the initial press so a wide handle doesn't jump to
// the pointer. A lost press cancels the drag without committing a size.
func (r *PanelResize) Update(mouse *hid.Mouse, scale float32, minimum, maximum int) (size int, released bool) {
	if r.edge == 0 {
		return 0, false
	}
	released = mouse.Released(hid.MouseButtonLeft)
	if !released && !mouse.Held(hid.MouseButtonLeft) && !mouse.Pressed(hid.MouseButtonLeft) {
		r.Cancel()
		return 0, false
	}
	delta := mouse.ScreenPosition().Subtract(r.start)
	move := delta.X()
	if r.edge == PanelTop || r.edge == PanelBottom {
		move = delta.Y()
	}
	if r.edge == PanelLeft || r.edge == PanelTop {
		move = -move
	}
	size = r.size + int(matrix.Round(move/matrix.Float(scale)))
	if released {
		r.Cancel()
	}
	return max(minimum, min(size, maximum)), released
}
