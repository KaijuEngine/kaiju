/******************************************************************************/
/* projection.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package matrix

// Project world up toward smaller top-left framebuffer coordinates.
// All backends consume the same matrix, including off-center projections.
func projectionY(y Float) Float { return -y }

// Mat4ToViewportSpace projects to pane-local pixels measured from bottom left.
// Mat4ToScreenSpace remains the framebuffer (top-left) API.
func Mat4ToViewportSpace(point Vec3, view, projection Mat4, size Vec2) (Vec3, bool) {
	p, ok := Mat4ToScreenSpace(point, view, projection, Vec4{0, 0, size.X(), size.Y()})
	if ok && projection[x1y1] < 0 {
		p[1] = size.Y() - p.Y()
	}
	return p, ok
}
