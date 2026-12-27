/******************************************************************************/
/* snapshot_camera.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package cameras

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

type SnapshotCamera struct {
	pixels           PixelLayout
	view             matrix.Mat4
	iView            matrix.Mat4
	projection       matrix.Mat4
	iProjection      matrix.Mat4
	frustum          geometry.Frustum
	position         matrix.Vec3
	lookAt           matrix.Vec3
	nearPlane        float32
	farPlane         float32
	width            float32
	height           float32
	viewport         matrix.Vec4
	orthographic     bool
	csmProjections   []matrix.Mat4
	cascadeCount     uint8
	cascadeDistances [4]float32
}

func NewSnapshotCamera(camera Camera) *SnapshotCamera {
	if camera == nil {
		return nil
	}
	c := &SnapshotCamera{}
	c.Capture(camera)
	return c
}

// Capture copies the current camera into an exclusively owned snapshot.
// The receiver's projection storage can be reused once its readers are done.
func (c *SnapshotCamera) Capture(camera Camera) {
	csm := append(c.csmProjections[:0], camera.LightFrustumCSMProjections()...)
	view := camera.View()
	// Built-in cameras already maintain the inverse when the view changes.
	// Custom cameras only expose View, so reuse our inverse while it matches.
	iView := c.iView
	switch src := camera.(type) {
	case *StandardCamera:
		iView = src.iView
	case *TurntableCamera:
		iView = src.iView
	default:
		if view != c.view || c.cascadeCount == 0 {
			iView = view
			iView.Inverse()
		}
	}
	*c = SnapshotCamera{
		pixels:           LayoutOf(camera),
		view:             view,
		iView:            iView,
		projection:       camera.Projection(),
		iProjection:      camera.InverseProjection(),
		frustum:          camera.Frustum(),
		position:         camera.Position(),
		lookAt:           camera.LookAt(),
		nearPlane:        camera.NearPlane(),
		farPlane:         camera.FarPlane(),
		width:            camera.Width(),
		height:           camera.Height(),
		viewport:         camera.Viewport(),
		orthographic:     camera.IsOrthographic(),
		csmProjections:   csm,
		cascadeCount:     camera.NumCSMCascades(),
		cascadeDistances: camera.CSMCascadeDistances(),
	}
}

func (c *SnapshotCamera) SetPosition(position matrix.Vec3)      { c.position = position }
func (c *SnapshotCamera) SetFOV(float32)                        {}
func (c *SnapshotCamera) SetNearPlane(near float32)             { c.nearPlane = near }
func (c *SnapshotCamera) SetFarPlane(far float32)               { c.farPlane = far }
func (c *SnapshotCamera) SetWidth(width float32)                { c.width = width }
func (c *SnapshotCamera) SetHeight(height float32)              { c.height = height }
func (c *SnapshotCamera) ViewportChanged(width, height float32) { c.width, c.height = width, height }
func (c *SnapshotCamera) SetProperties(_, near, far, width, height float32) {
	c.nearPlane, c.farPlane, c.width, c.height = near, far, width, height
}
func (c *SnapshotCamera) SetLookAt(position matrix.Vec3)       { c.lookAt = position }
func (c *SnapshotCamera) SetLookAtWithUp(point, _ matrix.Vec3) { c.lookAt = point }
func (c *SnapshotCamera) SetPositionAndLookAt(position, lookAt matrix.Vec3) {
	c.position, c.lookAt = position, lookAt
}

// Deprecated: Use ViewForward.
func (c *SnapshotCamera) Forward() matrix.Vec3 { return c.ViewForward() }

func (c *SnapshotCamera) ViewForward() matrix.Vec3 { return c.iView.ViewForward() }

func (c *SnapshotCamera) Right() matrix.Vec3 {
	return matrix.Vec3{c.iView[matrix.Mat4x0y0], c.iView[matrix.Mat4x1y0], c.iView[matrix.Mat4x2y0]}
}

func (c *SnapshotCamera) Up() matrix.Vec3 {
	return matrix.Vec3{c.iView[matrix.Mat4x0y1], c.iView[matrix.Mat4x1y1], c.iView[matrix.Mat4x2y1]}
}

func (c *SnapshotCamera) RayCast(cursorPosition matrix.Vec2) geometry.Ray {
	return cameraRay(c, cursorPosition, c.position, c.pixels)
}

func (c *SnapshotCamera) TryPlaneHit(cursorPosition matrix.Vec2, planePos, planeNml matrix.Vec3) (matrix.Vec3, bool) {
	r := c.RayCast(cursorPosition)
	d := matrix.Vec3Dot(planeNml, r.Direction)
	if matrix.Abs(d) < matrix.FloatSmallestNonzero {
		return matrix.Vec3Zero(), false
	}
	distance := matrix.Vec3Dot(planePos.Subtract(r.Origin), planeNml) / d
	if distance < 0 {
		return matrix.Vec3Zero(), false
	}
	return r.Point(distance), true
}

func (c *SnapshotCamera) ForwardPlaneHit(cursorPosition matrix.Vec2, planePos matrix.Vec3) (matrix.Vec3, bool) {
	return c.TryPlaneHit(cursorPosition, planePos, c.Forward())
}

func (c *SnapshotCamera) Position() matrix.Vec3                     { return c.position }
func (c *SnapshotCamera) Width() float32                            { return c.width }
func (c *SnapshotCamera) Height() float32                           { return c.height }
func (c *SnapshotCamera) View() matrix.Mat4                         { return c.view }
func (c *SnapshotCamera) Projection() matrix.Mat4                   { return c.projection }
func (c *SnapshotCamera) InverseProjection() matrix.Mat4            { return c.iProjection }
func (c *SnapshotCamera) LookAt() matrix.Vec3                       { return c.lookAt }
func (c *SnapshotCamera) NearPlane() float32                        { return c.nearPlane }
func (c *SnapshotCamera) FarPlane() float32                         { return c.farPlane }
func (c *SnapshotCamera) IsOrthographic() bool                      { return c.orthographic }
func (c *SnapshotCamera) Viewport() matrix.Vec4                     { return c.viewport }
func (c *SnapshotCamera) Frustum() geometry.Frustum                 { return c.frustum }
func (c *SnapshotCamera) LightFrustumCSMProjections() []matrix.Mat4 { return c.csmProjections }
func (c *SnapshotCamera) NumCSMCascades() uint8                     { return c.cascadeCount }
func (c *SnapshotCamera) CSMCascadeDistances() [4]float32           { return c.cascadeDistances }
func (c *SnapshotCamera) IsDirty() bool                             { return true }
func (c *SnapshotCamera) NewFrame()                                 {}
